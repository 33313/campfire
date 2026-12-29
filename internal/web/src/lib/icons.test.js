import { test } from "node:test";
import assert from "node:assert/strict";
import { NAV, PRIORITY, BUCKET_ICONS } from "./icons.js";

test("no two glyphs in a set share their path data", () => {
  for (const [name, set] of Object.entries({
    NAV, BUCKET_ICONS, PRIORITY: Object.fromEntries(
      Object.entries(PRIORITY).map(([k, p]) => [k, p.body])),
  })) {
    const byBody = new Map();
    for (const [key, body] of Object.entries(set)) {
      const seen = byBody.get(body);
      assert.equal(seen, undefined, `${name}.${key} and ${name}.${seen} are the same glyph`);
      byBody.set(body, key);
    }
  }
});
