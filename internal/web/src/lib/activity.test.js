import { test } from "node:test";
import assert from "node:assert/strict";
import { fetchActivity, loadOlder, older } from "./activity.js";
import { createPager } from "./pages.js";

const range = (from, to) => Array.from({ length: to - from + 1 }, (_, i) => from + i);

function serveActivity(t, comments, seqs) {
  const page = (all, query, limit) => {
    const before = Number(query.get("before")) || Infinity;
    const from = Number(query.get("from"));
    return from ? all.filter((n) => n >= from) : all.filter((n) => n < before).slice(-limit);
  };
  t.mock.method(globalThis, "fetch", async (address) => {
    const { pathname, searchParams } = new URL(address, "http://campfire.test");
    return Response.json(pathname.endsWith("/history")
      ? { entries: page(seqs, searchParams, 100).reverse().map((seq) => ({ seq })), total: seqs.length }
      : { entries: page(comments, searchParams, 200).map((id) => ({ id })), total: comments.length });
  });
}

const read = async (itemId, shown) => {
  const [comments, history] = await Promise.all(fetchActivity(itemId, shown));
  return { itemId, comments, history };
};

test("older entries join at the right end, and a refresh keeps them", async (t) => {
  const comments = range(1, 450);
  const seqs = range(1, 250);
  serveActivity(t, comments, seqs);
  const pager = createPager(async () => {});
  let shown = await read(7);
  assert.equal(older(shown.comments), 250);
  await loadOlder("comments", pager, () => shown);
  await loadOlder("history", pager, () => shown);
  assert.deepEqual(shown.comments.entries.map((c) => c.id), range(51, 450));
  assert.deepEqual(shown.history.entries.map((e) => e.seq), range(51, 250).reverse());

  comments.push(451);
  comments.splice(comments.indexOf(60), 1);
  shown = await read(7, shown);
  assert.deepEqual(shown.comments.entries.map((c) => c.id), range(51, 451).filter((n) => n !== 60));
  assert.equal(older(shown.comments), 50);
});

test("asking twice for older comments adds them once", async (t) => {
  serveActivity(t, range(1, 450), range(1, 5));
  const pager = createPager(async () => {});
  const shown = await read(7);
  await Promise.all([loadOlder("comments", pager, () => shown), loadOlder("comments", pager, () => shown)]);
  assert.deepEqual(shown.comments.entries.map((c) => c.id), range(51, 450));
});

test("older comments of an item that is no longer shown are dropped", async (t) => {
  serveActivity(t, range(1, 450), range(1, 5));
  let shown = await read(7);
  const loading = loadOlder("comments", createPager(async () => {}), () => shown);
  shown = await read(8);
  await loading;
  assert.equal(shown.comments.entries.length, 200);
  shown = null;
  await loadOlder("comments", createPager(async () => {}), () => shown);
});
