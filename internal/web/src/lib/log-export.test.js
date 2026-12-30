import { test } from "node:test";
import assert from "node:assert/strict";
import { everyRow } from "./log-export.js";

const pages = {
  0: { events: [{ seq: 5, at: 9, actorName: "marta", field: "title", oldValue: "a\tb\nc", newValue: "d" }, { seq: 4, at: 8 }], cursor: 4 },
  4: { events: [{ seq: 3, at: 7 }] },
};

test("every page is exported, one line per event", async () => {
  const counts = [];
  const rows = await everyRow(async (before) => pages[before], (n) => counts.push(n));
  assert.deepEqual(rows, ["5\t9\tmarta\t\ttitle\ta b c\td\t", "4\t8\t\t\t\t\t\t", "3\t7\t\t\t\t\t\t"]);
  assert.deepEqual(counts, [2]);
});

test("a page that fails ends the export", async () => {
  await assert.rejects(everyRow(async (before) => {
    if (before) throw new Error("offline");
    return pages[0];
  }, () => {}), /offline/);
});
