import { test } from "node:test";
import assert from "node:assert/strict";
import { placeAfter, positionOf, stepTarget } from "./reorder.js";

const stepped = (order, ids, by) => {
  const target = stepTarget(order, ids, by);
  return target && placeAfter(order.map((id) => ({ id })), ids, target.after).map((i) => i.id);
};

test("a step moves an item past its neighbour and stops at either end", () => {
  assert.deepEqual(stepTarget([1, 2, 3, 4], [3], -1), { after: 1, before: 2 });
  assert.deepEqual(stepTarget([1, 2, 3, 4], [2], 1), { after: 3, before: 4 });
  assert.deepEqual(stepTarget([1, 2, 3], [2], -1), { after: 0, before: 1 });
  assert.deepEqual(stepTarget([1, 2, 3], [2], 1), { after: 3, before: 0 });
  assert.equal(stepTarget([1, 2, 3], [1], -1), null);
  assert.equal(stepTarget([1, 2, 3], [3], 1), null);
});

test("selected items gather and move past the neighbour together", () => {
  assert.deepEqual(stepped([1, 2, 3, 4, 5], [2, 4], -1), [2, 4, 1, 3, 5]);
  assert.deepEqual(stepped([1, 2, 3, 4, 5], [2, 4], 1), [1, 3, 5, 2, 4]);
  assert.equal(stepped([1, 2, 3], [1, 2], -1), null);
});

test("the position read out counts from one", () => {
  assert.equal(positionOf("SOL-4", [9, 4, 7], [4], 12), "SOL-4, 2 of 12");
  assert.equal(positionOf("SOL-4", [9, 4, 7], [4, 7], 12), "2 items, 2 to 3 of 12");
  assert.equal(positionOf("SOL-4", [9, 7], [4], 12), "");
});
