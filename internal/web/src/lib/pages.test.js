import { test } from "node:test";
import assert from "node:assert/strict";
import { PAGE, append, createPager, loadedOf } from "./pages.js";

const cards = (from, to, version = 1) =>
  Array.from({ length: to - from + 1 }, (_, i) => ({ id: from + i, version }));
const column = (id, items, count, cursor = "") => ({ state: { id }, items, count, cursor });
const refusal = () => Object.assign(new Error("expired"), { status: 400, field: "cursor" });

test("a card that moved while a page was loading appears once, where its newest version is", () => {
  const todo = column(1, cards(1, 3), 5, "c3");
  const doing = column(2, cards(4, 4, 2), 1);
  append([todo, doing], 1, { items: [{ id: 2, version: 2 }, { id: 4, version: 1 }, { id: 5, version: 1 }], count: 4 });
  assert.deepEqual(todo.items.map((i) => [i.id, i.version]), [[1, 1], [3, 1], [2, 2], [5, 1]]);
  assert.deepEqual(doing.items.map((i) => i.id), [4]);
  assert.equal(todo.cursor, "");
});

test("a refresh asks for what is loaded, for room to grow in a complete column, and for dropped cards", () => {
  const short = column(1, cards(1, 5), 5);
  const partial = column(2, [...cards(1, PAGE), { id: 999, version: 1, kept: true }], 500, "c");
  const complete = column(3, cards(1, PAGE), PAGE, "c");
  assert.deepEqual(loadedOf([short, partial, complete]), [`2:${PAGE}:${PAGE}`, `3:${2 * PAGE}:${PAGE}`]);
  assert.deepEqual(loadedOf([partial], { stateId: 2, ids: [7, 8] }), [`2:${PAGE + 2}:8`]);
});

test("an expired cursor reloads the list once, then asks again", async () => {
  let cursor = "old";
  let reloads = 0;
  const pager = createPager(async () => { reloads++; cursor = "new"; });
  const fetch = async () => { if (cursor === "old") throw refusal(); return cursor; };
  assert.equal(await pager.next(fetch), "new");
  assert.equal(reloads, 1);
});

test("a cursor refused again after the reload is an error, and so is any other failure", async () => {
  let reloads = 0;
  const pager = createPager(async () => { reloads++; });
  await assert.rejects(pager.next(async () => { throw refusal(); }), /expired/);
  assert.equal(reloads, 1);
  await assert.rejects(pager.next(async () => { throw new Error("offline"); }), /offline/);
  assert.equal(reloads, 1);
});

test("a page that a refresh overtook is fetched again", async () => {
  const pager = createPager(async () => {});
  let calls = 0;
  const page = await pager.next(async () => {
    if (!calls++) await pager.during(async () => {});
    return calls;
  });
  assert.equal(page, 2);
});
