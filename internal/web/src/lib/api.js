class ApiError extends Error {
  constructor(status, body) {
    const err = (body && body.error) || {};
    super(err.message || "something went wrong");
    this.status = status;
    this.code = err.code || "internal";
    this.field = err.field;
    this.span = err.span;
  }
}
export { ApiError };

const memo = new Map();
const MEMO = 64;
const USERS = 200;
let peeking = false;

const SESSION = "/api/auth/session";
const SIGNS_IN = /^\/api\/auth\/(signin|redeem)$/;
let signInAgain = null;
let signingIn = null;

export function onSessionEnd(fn) { signInAgain = fn; }

async function sessionEnded(path) {
  if (!signInAgain || SIGNS_IN.test(path)) return false;
  if (signingIn || path === SESSION) return true;
  const check = await fetch(SESSION, { credentials: "same-origin" }).catch(() => null);
  return check?.status === 401;
}

async function request(method, path, body, signal, extra = "") {
  const kept = method === "GET" ? memo.get(path) : null;
  const raw = body instanceof Blob;
  const headers = body === undefined ? {} : { "Content-Type": raw ? body.type : "application/json" };
  if (kept) headers["If-None-Match"] = kept.tag;
  const res = await fetch(path + extra, {
    method,
    signal,
    headers,
    body: body === undefined || raw ? body : JSON.stringify(body),
    credentials: "same-origin",
  });
  if (res.status === 304 && kept) {
    remember(path, kept);
    return JSON.parse(kept.text);
  }
  if (res.status === 204) return null;
  if (res.status === 401 && await sessionEnded(path)) {
    await (signingIn ||= signInAgain().finally(() => { signingIn = null; }));
    return request(method, path, body, signal, extra);
  }
  let parsed = null;
  const text = await res.text();
  if (text) {
    try { parsed = JSON.parse(text); } catch { parsed = null; }
  }
  if (!res.ok) {
    memo.delete(path);
    throw new ApiError(res.status, parsed);
  }
  const tag = res.headers.get("ETag");
  if (tag && method === "GET" && !/&(cursor|before)=(?!0)/.test(path)) remember(path, { tag, text });
  return parsed;
}

function remember(path, entry) {
  memo.delete(path);
  memo.set(path, entry);
  if (memo.size > MEMO) memo.delete(memo.keys().next().value);
}

export function peek(call) {
  peeking = true;
  try { return call(); } finally { peeking = false; }
}

export function forget() { memo.clear(); }

const get = (p, signal, extra) => {
  if (!peeking) return request("GET", p, undefined, signal, extra);
  const kept = memo.get(p);
  return kept ? JSON.parse(kept.text) : undefined;
};
const post = (p, b) => request("POST", p, b === undefined ? {} : b);
const patch = (p, b) => request("PATCH", p, b);
const put = (p, b) => request("PUT", p, b);
const del = (p) => request("DELETE", p);

function filterQuery(filter = {}, { cursor, limit } = {}) {
  const q = new URLSearchParams();
  if (filter.csql?.trim()) q.set("csql", filter.csql);
  for (const id of filter.viewIds || []) q.append("view", id);
  if (filter.tz) q.set("tz", filter.tz);
  if (filter.hideDoneBuckets) q.set("hideDoneBuckets", "1");
  if (cursor) q.set("cursor", cursor);
  if (limit) q.set("limit", limit);
  return q;
}

function bucketQuery({ teamId, scope, all, text, csql }) {
  const q = new URLSearchParams({ team: teamId, scope });
  if (all) q.set("all", "1");
  if (text?.trim()) q.set("q", text);
  if (csql) q.set("csql", csql);
  return q;
}

const loadedQuery = (loaded = []) => loaded.map((l) => `&loaded=${l}`).join("");

const recent = (path, limit, { from, before }) =>
  get(`${path}?limit=${limit}${before ? `&before=${before}` : ""}`, undefined, from ? `&from=${from}` : "");

export const api = {
  getInstance: () => get("/api/instance"),
  getInstanceStatus: () => get("/api/instance/status"),
  getUpdates: () => get("/api/instance/updates"),
  installUpdate: () => post("/api/instance/updates"),
  checkUpdates: () => post("/api/instance/updates/check"),
  setAutomaticUpdates: (automatic) => put("/api/instance/updates", { automatic }),
  suggestItems: (q, team) => get(`/api/items/suggestions?${new URLSearchParams(team ? { q, team } : { q })}`),
  addManualPull: (id, url) => post(`/api/items/${id}/pull-requests`, { url }),
  removeManualPull: (id, pull) => del(`/api/items/${id}/pull-requests/${pull}`),
  getThemes: () => get("/api/themes"),
  setThemes: (scope, body) => put(`/api/themes/${scope}`, body),
  setAppearance: (body) => put("/api/instance/appearance", body),
  setTabIcon: (file) => put("/api/instance/icon", file),
  removeTabIcon: () => del("/api/instance/icon"),
  getData: () => get("/api/instance/data"),
  moveData: (directory) => post("/api/instance/data", { directory }),
  createIconSet: (body) => post("/api/icon-sets", body),
  updateIconSet: (id, body) => patch(`/api/icon-sets/${id}`, body),
  deleteIconSet: (id) => del(`/api/icon-sets/${id}`),
  bootstrap: (username, password) => post("/api/instance/bootstrap", { username, password }),
  signIn: (username, password, code) => post("/api/auth/signin", { username, password, code }),
  signOut: () => post("/api/auth/signout"),
  getSession: () => get(SESSION),
  checkLink: (token) => post("/api/auth/link", { token }),
  redeemLink: (token, username, password, code) => post("/api/auth/redeem", { token, username, password, code }),
  changePassword: (current, next) => post("/api/auth/password", { current, next }),
  setupTotp: () => post("/api/auth/totp/setup"),
  enableTotp: (secret, code) => post("/api/auth/totp/enable", { secret, code }),
  disableTotp: (password) => post("/api/auth/totp/disable", { password }),
  countRecoveryCodes: () => get("/api/auth/totp/recovery-codes"),
  createRecoveryCodes: (password) => post("/api/auth/totp/recovery-codes", { password }),
  resetTotp: (userId) => del(`/api/users/${userId}/totp`),

  listUsers: async () => {
    const everyone = [];
    for (let page = null; !page || page.length === USERS; ) {
      page = await get(`/api/users?after=${everyone.at(-1)?.id || 0}&limit=${USERS}`);
      everyone.push(...page);
    }
    return everyone;
  },
  createUser: (body) => post("/api/users", body),
  updateUser: (id, body) => patch(`/api/users/${id}`, body),
  createPasswordReset: (id) => post(`/api/users/${id}/reset`),
  updateProfile: (contact, avatar, bio) => patch("/api/profile", { contact, avatar, bio }),
  getProfile: (username) => get(`/api/users/${encodeURIComponent(username)}/profile`),
  createInvitation: () => post("/api/invitations"),
  listAgentTokens: (userId) => get(`/api/agent-tokens?userId=${userId}`),
  issueAgentToken: (name) => post("/api/agent-tokens", { name }),
  revokeAgentToken: (id) => del(`/api/agent-tokens/${id}`),

  listTeams: (includeArchived) => get(`/api/teams${includeArchived ? "?includeArchived=1" : ""}`),
  createTeam: (name, shortCode) => post("/api/teams", { name, shortCode }),
  getTeam: (id) => get(`/api/teams/${id}`),
  updateTeam: (id, body) => patch(`/api/teams/${id}`, body),
  archiveTeam: (id, archived) => post(`/api/teams/${id}/archive`, { archived }),
  listMembers: (id) => get(`/api/teams/${id}/members`),
  setMember: (teamId, userId, role) => put(`/api/teams/${teamId}/members/${userId}`, { role }),
  removeMember: (teamId, userId) => del(`/api/teams/${teamId}/members/${userId}`),
  listWorkStates: (id) => get(`/api/teams/${id}/states`),
  createWorkState: (id, name, role) => post(`/api/teams/${id}/states`, { name, role }),
  updateWorkState: (id, body) => patch(`/api/states/${id}`, body),
  deleteWorkState: (id) => del(`/api/states/${id}`),

  getBoard: (teamId, filter, allDone, limit = 100, signal, loaded) => {
    const q = filterQuery(filter, { limit });
    if (allDone) q.set("allDone", "1");
    return get(`/api/teams/${teamId}/board?${q}`, signal, loadedQuery(loaded));
  },
  getBoardColumn: (teamId, stateId, filter, allDone, cursor, limit = 100) => {
    const q = filterQuery(filter, { cursor, limit });
    if (allDone) q.set("allDone", "1");
    return get(`/api/teams/${teamId}/board/${stateId}?${q}`);
  },
  getBacklog: (teamId, filter, cursor = "", limit = 100, signal, loaded) =>
    get(`/api/teams/${teamId}/backlog?${filterQuery(filter, { cursor, limit })}`, signal, loadedQuery(loaded)),
  listSavedViews: (teamId) => get(`/api/teams/${teamId}/views`),
  createSavedView: (body) => post("/api/views", body),
  updateSavedView: (id, body) => patch(`/api/views/${id}`, body),
  deleteSavedView: (id) => del(`/api/views/${id}`),
  listBuckets: (index, cursor = "", signal) =>
    get(`/api/buckets?${bucketQuery(index)}&limit=60${cursor ? `&cursor=${cursor}` : ""}`, signal),
  listBucketStates: (index) => get(`/api/buckets/states?${bucketQuery(index)}`),

  listItems: (filter, cursor = "", limit = 100) => get(`/api/items?${filterQuery(filter, { cursor, limit })}`),
  createItem: (body) => post("/api/items", body),
  bulkEditItems: (body) => post("/api/items/bulk", body),
  getItem: (id) => get(`/api/items/${id}`),
  updateItem: (id, body) => patch(`/api/items/${id}`, body),
  deleteItem: (id) => del(`/api/items/${id}`),
  getItemImpact: (id) => get(`/api/items/${id}/impact`),
  moveItem: (id, stateId, reason, note) => post(`/api/items/${id}/move`, { stateId, reason, note }),
  rankItem: (id, stateId, afterId, beforeId) =>
    post(`/api/items/${id}/rank`, { stateId, afterId, beforeId }),
  getBucketContents: (id) => get(`/api/items/${id}/contents`),
  addLabel: (id, name) => post(`/api/items/${id}/labels`, { name }),
  removeLabel: (id, name) => del(`/api/items/${id}/labels/${encodeURIComponent(name)}`),
  addRelation: (id, toId, kind) => post(`/api/items/${id}/relations`, { toId, kind }),
  removeRelation: (id) => del(`/api/relations/${id}`),
  listComments: (id, span = {}) => recent(`/api/items/${id}/comments`, 200, span),
  getItemHistory: (id, span = {}) => recent(`/api/items/${id}/history`, 100, span),
  addComment: (id, body) => post(`/api/items/${id}/comments`, body),
  updateComment: (id, body) => patch(`/api/comments/${id}`, body),
  deleteComment: (id) => del(`/api/comments/${id}?media=1`),
  gallery: (id, after = 0, countOnly = false) => get(`${id ? `/api/items/${id}/media` : "/api/unassigned-media"}?after=${after}&countOnly=${countOnly}`),
  reserveMedium: (id, name, key) => post(`/api/items/${id}/media`, { name, key }),
  deleteMedia: (ids, force = false) => post("/api/media/delete", { ids, force }),
  uploadErrors: () => get("/api/upload-errors"),
  dismissUploadError: (id) => del(`/api/upload-errors/${id}`),
  lookupItem: (identifier) => get(`/api/lookup/${encodeURIComponent(identifier)}`),
  listLabels: () => get("/api/labels"),

  listForges: () => get("/api/forges"),
  addForge: (body) => post("/api/forges", body),
  setForgeToken: (id, token) => patch(`/api/forges/${id}`, { token }),
  rotateForgeSecret: (id) => post(`/api/forges/${id}/secret`),
  deleteForge: (id) => del(`/api/forges/${id}`),
  syncForge: (id) => post(`/api/forges/${id}/sync`),

  getLog: (params, signal) => get(`/api/log?${new URLSearchParams(params)}`, signal),
  listSnapshots: () => get("/api/snapshots"),
  importSnapshot: async (file) => {
    await get(`/api/snapshots/import?size=${file.size}&zip=${/\.db$/i.test(file.name) ? 0 : 1}`);
    return post("/api/snapshots/import", file);
  },
  exportSnapshot: (name) => `/api/snapshots/${encodeURIComponent(name)}/export`,
  createSnapshot: () => post("/api/snapshots"),
  deleteSnapshot: (name) => del(`/api/snapshots/${encodeURIComponent(name)}`),
  applySnapshot: (name, missing) => post(`/api/snapshots/${encodeURIComponent(name)}/restore`, { confirm: "RESTORE", missing }),
  restoreStatus: (id) => get(`/api/instance?restore=${encodeURIComponent(id)}`),
  verifySnapshot: (path) => post("/api/restore", { path }),
  restoreAt: (at) => post("/api/restore", { at }),
};
