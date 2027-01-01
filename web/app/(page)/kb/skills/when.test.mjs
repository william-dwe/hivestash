import assert from "node:assert/strict";
import test from "node:test";
import { ago, day } from "./when.ts";

test("dates and ages read plainly", () => {
  assert.equal(day("2027-01-03"), "3 Jan 2027");
  const now = Date.parse("2027-01-03T12:00:00Z");
  assert.equal(ago("2027-01-03T11:59:40Z", now), "just now");
  assert.equal(ago("2027-01-03T11:55:00Z", now), "5 minutes ago");
  assert.equal(ago("2027-01-03T11:00:00Z", now), "1 hour ago");
  assert.equal(ago("2027-01-01T11:00:00Z", now), "2 days ago");
});
