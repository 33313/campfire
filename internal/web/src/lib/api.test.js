import { test } from "node:test";
import assert from "node:assert/strict";
import { api, ApiError, forget, peek } from "./api.js";

test("a revalidated response and a preview each read a fresh copy", async (t) => {
  t.after(forget);
  const fetch = t.mock.method(globalThis, "fetch", async () => Response.json(
    { title: "Original" }, { headers: { ETag: '"v1"' } }));
  const read = () => api.getItem(42);
  (await read()).title = "Edited";
  const preview = peek(read);
  assert.equal(preview.title, "Original");
  preview.title = "Preview";
  fetch.mock.mockImplementation(async () => new Response(null, { status: 304 }));
  assert.deepEqual(await read(), { title: "Original" });
  assert.equal(fetch.mock.callCount(), 2);
  assert.equal(fetch.mock.calls[1].arguments[1].headers["If-None-Match"], '"v1"');
});

test("the list of users goes on past the server's page size", async (t) => {
  t.after(forget);
  const people = Array.from({ length: 400 }, (_, i) => ({ id: 2 * i + 1 }));
  const fetch = t.mock.method(globalThis, "fetch", async (path) => {
    const query = new URL(path, "http://campfire").searchParams;
    const after = people.filter((u) => u.id > +query.get("after"));
    return Response.json(after.slice(0, +query.get("limit")));
  });
  assert.deepEqual(await api.listUsers(), people);
  assert.equal(fetch.mock.callCount(), 3);
});

test("a failed refresh removes the previous preview", async (t) => {
  t.after(forget);
  const fetch = t.mock.method(globalThis, "fetch", async () => Response.json(
    { title: "Old" }, { headers: { ETag: '"v1"' } }));
  const read = () => api.getItem(42);
  await read();
  fetch.mock.mockImplementation(async () => Response.json(
    { error: { code: "not_found", message: "Missing" } }, { status: 404 }));
  await assert.rejects(read(), (err) => err instanceof ApiError && err.status === 404 && err.code === "not_found");
  assert.equal(peek(read), undefined);
});
