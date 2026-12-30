import { afterEach, beforeEach, mock, test } from "node:test";
import assert from "node:assert/strict";
import { ago, daysUntil, when, whenDay } from "./format.js";

const zone = process.env.TZ;
const micros = (iso) => Date.parse(iso) * 1000;
const at = (iso) => mock.timers.setTime(Date.parse(iso));

beforeEach(() => {
  process.env.TZ = "Europe/Stockholm";
  mock.timers.enable({ apis: ["Date"] });
});
afterEach(() => {
  mock.timers.reset();
  if (zone === undefined) delete process.env.TZ;
  else process.env.TZ = zone;
});

test("a moment and a plain day read the same", () => {
  assert.equal(when(micros("2026-09-03T06:05:00+02:00")), "3 Sep 2026");
  assert.equal(when(micros("2026-09-03T06:05:00+02:00"), true), "3 Sep 2026, 06:05");
  assert.equal(whenDay("2026-09-03"), "3 Sep 2026");
  assert.equal(whenDay(""), "");
});

test("yesterday is the calendar day before, not a day's worth of hours", () => {
  const evening = micros("2026-06-10T22:00:00+02:00");
  at("2026-06-11T21:59:00+02:00");
  assert.equal(ago(evening), "23 h");
  at("2026-06-11T22:01:00+02:00");
  assert.equal(ago(evening), "yesterday");
  at("2026-06-12T00:30:00+02:00");
  assert.equal(ago(evening), "10 Jun 2026");
});

test("yesterday holds when the clocks change", () => {
  at("2026-03-30T00:30:00+02:00");
  assert.equal(ago(micros("2026-03-29T00:10:00+01:00")), "23 h");
  assert.equal(ago(micros("2026-03-28T23:50:00+01:00")), "23 h");
  at("2026-03-30T12:00:00+02:00");
  assert.equal(ago(micros("2026-03-29T00:10:00+01:00")), "yesterday");
  assert.equal(ago(micros("2026-03-28T23:50:00+01:00")), "28 Mar 2026");
  at("2026-10-25T23:50:00+01:00");
  assert.equal(ago(micros("2026-10-25T00:10:00+02:00")), "24 h");
  at("2026-10-26T23:50:00+01:00");
  assert.equal(ago(micros("2026-10-25T00:10:00+02:00")), "yesterday");
});

test("days until a deadline count calendar days across a clock change", () => {
  at("2026-03-28T23:30:00+01:00");
  assert.equal(daysUntil("2026-03-28"), 0);
  assert.equal(daysUntil("2026-03-30"), 2);
  assert.equal(daysUntil("2026-03-27"), -1);
});
