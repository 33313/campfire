import { test } from "node:test";
import assert from "node:assert/strict";
import { latest } from "./latest.js";

test("a superseded request cannot replace newer data or surface a stale error", async () => {
  const load = latest();
  const first = Promise.withResolvers();
  const second = Promise.withResolvers();
  const success = load(() => first.promise);
  const failure = load(() => second.promise);
  assert.deepEqual(await load(() => "current"), { value: "current" });
  first.resolve("old");
  second.reject(new Error("old"));
  assert.deepEqual(await success, { superseded: true });
  assert.deepEqual(await failure, { superseded: true });
});

test("the current request reports its failure", async () => {
  const error = new Error("offline");
  assert.deepEqual(await latest()(() => Promise.reject(error)), { error });
});
