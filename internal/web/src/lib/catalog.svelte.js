import { api } from "./api.js";
import { app } from "./state.svelte.js";
import { PRIORITY } from "./icons.js";
import { quote } from "./csql.js";

export const lists = $state({ buckets: null, states: null });

const stale = new Set(["buckets", "states"]);
const inflight = {};
let offeredRequest;
let statesOf = null;

const MARKS = {
  "item.created": ["buckets"], "item.updated": ["buckets"], "item.deleted": ["buckets"],
  "item.label_added": ["labels"], "item.label_removed": ["labels"],
  "work_state.created": ["states"], "work_state.updated": ["states"], "work_state.deleted": ["states"],
  "team.created": ["teams"], "team.updated": ["teams"], "team.archived": ["teams"],
  "user.created": ["users"], "user.updated": ["users"],
};

export function notice(kind) {
  for (const list of MARKS[kind] || []) stale.add(list);
}

export function staleAll() {
  for (const list of ["users", "labels", "teams", "buckets", "states"]) stale.add(list);
}

const FETCH = {
  users: async () => { app.users = (await api.listUsers()) || []; },
  labels: async () => { app.labels = (await api.listLabels()) || []; },
  teams: async () => { app.allTeams = (await api.listTeams()) || []; },
  buckets: async () => { lists.buckets = (await api.listItems({ csql: "kind = bucket" }, "", 200)).items || []; },
  states: async () => {
    statesOf = app.team?.id;
    lists.states = statesOf ? (await api.listWorkStates(statesOf)) || [] : [];
  },
};

const LIST = { assignee: "users", reporter: "users", label: "labels", bucket: "buckets",
  state: "states", team: "teams" };

export function ensure(field) {
  refresh(LIST[field]);
}

function refresh(list) {
  if (list === "states" && statesOf !== app.team?.id) stale.add("states");
  if (!list || !stale.has(list) || inflight[list]) return;
  stale.delete(list);
  inflight[list] = FETCH[list]().catch(() => stale.add(list)).finally(() => delete inflight[list]);
}

export async function buckets() {
  refresh("buckets");
  await inflight.buckets;
  return lists.buckets || [];
}

export function offeredBuckets() {
  return offeredRequest ||= api.listItems({ csql: "kind = bucket", hideDoneBuckets: true }, "", 200)
    .then((page) => page.items || []).catch(() => []).finally(() => { offeredRequest = null; });
}

export function values(field) {
  switch (field) {
    case "assignee": case "reporter":
      return [{ token: "me", label: "me" },
        ...(field === "assignee" ? [{ token: "none", label: "Unassigned" }] : []),
        ...app.users.map((u) => tok(u.username))];
    case "label":
      return [{ token: "none", label: "No labels" }, ...app.labels.map((l) => tok(l.name))];
    case "bucket":
      return [{ token: "none", label: "No bucket" },
        ...(lists.buckets || []).map((b) => ({ token: b.identifier, label: b.identifier, note: b.title }))];
    case "priority":
      return [1, 2, 3, 4].map((p) => ({ token: String(p), label: PRIORITY[p].name }));
    case "state":
      return [...new Set((lists.states || []).map((s) => s.name))].map(tok);
    case "kind":
      return [{ token: "ticket", label: "Tickets" }, { token: "bucket", label: "Buckets" }];
    case "team":
      return app.allTeams.map((t) => ({ token: t.shortCode, label: t.shortCode, note: t.name }));
  }
  return [];
}

const tok = (name) => ({ token: quote(name), label: name });

export function labelOf(field, token) {
  const v = values(field).find((x) => x.token === token);
  if (v) return field === "priority" ? `P${token}` : v.label;
  return token.startsWith('"') ? JSON.parse(token) : token;
}
