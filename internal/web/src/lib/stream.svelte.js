import { api } from "./api.js";
import { notice, staleAll } from "./catalog.svelte.js";

export const stream = $state({ status: "connecting", beat: 0 });

let source = null;
let started = false;
let cursor = 0;
let attempt = 0;
let retry = null;
let sleep = null;
let grace = 60000;
let batch = [];
let pending = null;
const subscribers = new Set();

const STATUS = "instance.status";
export const REORDERED = "item.reordered";

function subscribe(fn, wants) {
  const s = { fn, wants, due: false };
  subscribers.add(s);
  return () => subscribers.delete(s);
}

export function onNotify(fn, wants = () => true, { reorders = () => false } = {}) {
  return subscribe(fn, (n) => n.kind !== STATUS && (n.kind === REORDERED ? reorders(n) : wants(n)));
}

export function onInstance(fn, { fields = [], kinds = null }) {
  return subscribe(fn, (n) => (n.kind.startsWith("instance.")
    ? !n.field || fields.includes(n.field) : !!kinds?.test(n.kind)));
}

export function touches(n, ids, team = 0) {
  if (n.kind.startsWith("item.relation_")) return true;
  if (/^(item|comment)\./.test(n.kind)) return ids.has(n.identifier);
  return !n.teamId || n.teamId === team;
}

export function configure(hiddenTabGrace) {
  if (hiddenTabGrace >= 0) grace = hiddenTabGrace;
}

export function openStream() {
  started = true;
  clearTimeout(retry);
  source?.close();
  const resumed = cursor > 0;
  source = new EventSource(resumed ? `/api/stream?cursor=${cursor}` : "/api/stream");

  source.onopen = () => {
    attempt = 0;
    stream.status = "live";
    if (resumed) {
      batch.push({ kind: STATUS }, { kind: REORDERED });
      schedule();
    }
  };

  source.onmessage = (e) => {
    let n;
    try { n = JSON.parse(e.data); } catch { return; }
    if (n.kind === "reset") {
      staleAll();
      for (const s of subscribers) s.due = true;
      schedule();
      return;
    }
    if (n.seq) cursor = n.seq;
    if (n.kind === "hello" || !n.kind) return;
    notice(n.kind);
    if (n.kind !== STATUS) stream.beat++;
    batch.push(n);
    schedule();
  };

  source.onerror = () => {
    source.close();
    source = null;
    stream.status = "reconnecting";
    api.getSession().catch(() => {});
    retry =setTimeout(openStream, Math.min(30000, 1000 * 2 ** attempt++) * (0.5 + Math.random()));
  };
}

export function closeStream() {
  started = false;
  clearTimeout(retry);
  clearTimeout(sleep);
  source?.close();
  source = null;
}

function schedule() {
  if (!pending) pending = setTimeout(flush, 300 + Math.random() * 400);
}

function flush() {
  pending = null;
  for (const s of subscribers) if (!s.due && batch.some(s.wants)) s.due = true;
  batch = [];
  if (!document.hidden) run();
}

function run() {
  for (const s of subscribers) if (s.due) { s.due = false; s.fn(); }
}

document.addEventListener("visibilitychange", () => {
  if (!started) return;
  clearTimeout(sleep);
  if (document.hidden) {
    sleep = setTimeout(() => {
      clearTimeout(retry);
      source?.close();
      source = null;
      stream.status = "asleep";
    }, grace);
    return;
  }
  if (!source) wake();
  run();
});

addEventListener("online", () => { if (started && !source && !document.hidden) wake(); });

function wake() {
  attempt = 0;
  stream.status = "connecting";
  openStream();
}
