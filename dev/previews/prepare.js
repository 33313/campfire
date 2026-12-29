import { readdir, rename, utimes } from "node:fs/promises";
import { join } from "node:path";
import { DatabaseSync } from "node:sqlite";
import * as data from "../data.js";

const DAY = 86400000;
const HISTORY = 8 * DAY;
const SNAPSHOT_INTERVAL = DAY / 4;

export async function prepare(dir, mock) {
  const database = join(dir, "campfire.db");
  spreadHistory(database);
  addPullRequests(database, mock.shop);
  await ageSnapshots(join(dir, "snapshots"));
}

function addPullRequests(database, shop) {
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

async function ageSnapshots(dir) {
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

function spreadHistory(database) {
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
