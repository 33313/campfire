import { spawn } from "node:child_process";
import { mkdtemp, mkdir, readdir, rename, rm, utimes, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import * as data from "./data.js";

const DAY = 86400000;
const HISTORY = 8 * DAY;
const SNAPSHOT_INTERVAL = DAY / 4;
const day = (offset) => new Date(Date.now() + offset * DAY).toISOString().slice(0, 10);

export async function startInstance(binary, port) {
  const dir = await mkdtemp(join(tmpdir(), "campfire-showcase-"));
  const base = `http://127.0.0.1:${port}`;
  const database = join(dir, "campfire.db");
  await mkdir(join(dir, "snapshots"));
  await writeFile(join(dir, "campfire.json"), JSON.stringify({
    addr: `127.0.0.1:${port}`, database, mcp: { enabled: true } }));
  let server;

  async function start() {
    server = spawn(binary, ["-data", dir], { stdio: "inherit" });
    for (let i = 0; i < 100; i++) {
      if (await fetch(`${base}/api/instance`).then((r) => r.ok, () => false)) return;
      await new Promise((done) => setTimeout(done, 100));
    }
    throw new Error("the server did not start");
  }

  async function stop() {
    const closed = new Promise((done) => server.once("exit", done));
    server.kill("SIGTERM");
    await closed;
  }

  await start();
  return { base, database, snapshots: join(dir, "snapshots"), start, stop, remove: () => rm(dir, { recursive: true }) };
}

async function client(base, username) {
  let cookie = "";
  const call = async (method, path, body) => {
    const raw = body instanceof Uint8Array;
    const res = await fetch(base + path, {
      method, headers: { cookie, ...(!raw && { "content-type": "application/json" }) },
      body: raw ? body : body && JSON.stringify(body),
    });
    if (!res.ok) throw new Error(`${method} ${path}: ${res.status} ${await res.text()}`);
    cookie ||= (res.headers.get("set-cookie") || "").split(";")[0];
    const text = await res.text();
    return text ? JSON.parse(text) : null;
  };
  await call("POST", "/api/auth/signin", { username, password: data.PASSWORD });
  return call;
}

export async function seed({ base }, png) {
  const [owner] = data.people;
  await fetch(`${base}/api/instance/bootstrap`, {
    method: "POST", headers: { "content-type": "application/json" },
    body: JSON.stringify({ username: owner.name, password: data.PASSWORD }),
  });
  const as = { [owner.name]: await client(base, owner.name) };
  const admin = as[owner.name];
  const ids = { [owner.name]: (await admin("GET", "/api/auth/session")).user.id };
  for (const p of data.people.slice(1)) {
    ids[p.name] = (await admin("POST", "/api/users", { username: p.name, password: data.PASSWORD })).id;
    as[p.name] = await client(base, p.name);
  }
  const inline = async (svg) => `data:image/png;base64,${Buffer.from(await png(svg)).toString("base64")}`;
  for (const p of data.people) {
    const avatar = await inline(data.pictures.face(p.name[0].toUpperCase(), p.colour));
    await as[p.name]("PATCH", "/api/profile", { email: "", avatar, bio: p.bio });
  }

  const { name, shortCode, description } = data.team;
  const team = await admin("POST", "/api/teams", { name, shortCode });
  await admin("PATCH", `/api/teams/${team.id}`, { avatar: await inline(data.pictures.team), description });
  for (const p of data.people.slice(1)) {
    await admin("PUT", `/api/teams/${team.id}/members/${ids[p.name]}`, { role: "member" });
  }
  const states = await admin("GET", `/api/teams/${team.id}/states`);
  const state = Object.fromEntries([["todo", "To Do"], ["doing", "In Progress"], ["review", "In Review"], ["done", "Done"]]
    .map(([key, label]) => [key, states.find((s) => s.name === label).id]));

  const buckets = {};
  for (const [key, b] of Object.entries(data.buckets)) {
    buckets[key] = await as[b.assignee]("POST", "/api/items", {
      kind: "bucket", teamId: team.id, title: b.title, description: b.description, icon: b.icon,
      color: b.color, assigneeId: ids[b.assignee], plannedEnd: day(b.due), accepted: true,
    });
    await as[b.assignee]("POST", `/api/items/${buckets[key].id}/move`, { stateId: state.doing });
  }

  const items = {};
  for (const [column, title, bucket, priority, person, due] of data.tickets) {
    const call = as[person] || admin;
    const item = await call("POST", "/api/items", {
      kind: "ticket", teamId: team.id, title, bucketId: buckets[bucket].id, priority,
      labels: data.labels[title], accepted: column !== "backlog",
      ...(person && { assigneeId: ids[person] }), ...(due && { plannedEnd: day(due) }),
    });
    items[title] = item;
    const steps = { doing: ["doing"], review: ["doing", "review"], done: ["doing", "review", "done"] }[column] || [];
    for (const step of steps) await call("POST", `/api/items/${item.id}/move`, { stateId: state[step] });
  }

  const { title, image, description: describe, comments } = data.feature;
  const item = items[title];
  const upload = await as.priya("POST", `/api/items/${item.id}/media`, { name: image, key: "showcase-glazes" });
  await as.priya("PUT", `/api/uploads/${upload.id}`, await png(data.pictures.glazes));
  await as.priya("PATCH", `/api/items/${item.id}`, { description: describe(`/${item.identifier}/media/${image}`) });
  for (const [person, body] of comments) await as[person]("POST", `/api/items/${item.id}/comments`, { body });
  await as.priya("POST", `/api/items/${item.id}/relations`, {
    toId: items["Fire the second batch of bowls"].id, kind: "blocks" });

  const shop = items[data.code.title];
  await as.jonas("PATCH", `/api/items/${shop.id}`, { description: data.code.description });

  for (const v of data.views) await admin("POST", "/api/views", { teamId: team.id, ...v });
  for (let i = 0; i < 3; i++) await admin("POST", "/api/snapshots", {});
  return { team, item, shop, ids, buckets, items };
}

export async function runAgent({ base }, { team, ids, buckets, items }) {
  const [owner] = data.people;
  const call = await client(base, owner.name);
  const { token } = await call("POST", "/api/agent-tokens", { name: data.agent.token });
  const tool = async (name, args) => {
    const res = await fetch(`${base}/mcp`, {
      method: "POST", headers: { "content-type": "application/json", authorization: `Bearer ${token}` },
      body: JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/call", params: { name, arguments: args } }),
    });
    const { result, error } = await res.json();
    if (error || result.isError) throw new Error(`${name}: ${JSON.stringify(error || result)}`);
  };
  const [commented, body] = data.agent.comment;
  await tool("add_comment", { itemId: items[commented].id, body });
  for (const [title, bucket, priority, person] of data.agent.tickets) {
    await tool("create_item", { kind: "ticket", teamId: team.id, title, bucketId: buckets[bucket].id, priority,
      assigneeId: ids[person] });
  }
}

export function addPullRequests(database, shop) {
  const db = new DatabaseSync(database);
  const { repo, pulls } = data.code;
  for (const [number, title, state] of pulls) {
    const url = `https://github.com/${repo}/pull/${number}`;
    const { lastInsertRowid } = db.prepare(`INSERT INTO pull_requests
      (remote, repo, number, title, url, state, author, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`)
      .run(`https://github.com#${number}`, repo, number, `${shop.identifier}: ${title}`, url, state, "jonas", number);
    db.prepare("INSERT INTO item_pull_requests (item_id, pull_request_id) VALUES (?, ?)").run(shop.id, lastInsertRowid);
  }
  db.close();
}

export async function ageSnapshots(dir) {
  const names = (await readdir(dir)).filter((n) => n.endsWith(".db")).sort().reverse();
  for (const [i, name] of names.entries()) {
    const taken = new Date(Date.now() - i * SNAPSHOT_INTERVAL);
    const stamp = taken.toISOString().slice(0, 19).replace(/[-:]/g, "").replace("T", "-");
    const renamed = join(dir, name.replace(/\d{8}-\d{6}/, stamp));
    await rename(join(dir, name), renamed);
    await rename(join(dir, `${name}.media`), `${renamed}.media`);
    await utimes(renamed, taken, taken);
  }
}

export function spreadHistory(database) {
  const db = new DatabaseSync(database);
  const { first, last } = db.prepare("SELECT min(at) first, max(at) last FROM events").get();
  const columns = [["events", "at"], ["items", "created_at"], ["items", "updated_at"], ["items", "actual_start"],
    ["items", "actual_end"], ["comments", "created_at"], ["comments", "updated_at"]];
  const scale = (HISTORY * 1000) / (last - first);
  db.exec("BEGIN");
  for (const [table, column] of columns) {
    db.prepare(`UPDATE ${table} SET ${column} = CAST(? - (? - ${column}) * ? AS INTEGER) WHERE ${column} IS NOT NULL`)
      .run(last, last, scale);
  }
  db.exec("COMMIT");
  db.close();
}
