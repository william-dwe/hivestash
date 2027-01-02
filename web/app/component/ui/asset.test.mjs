import assert from "node:assert/strict";
import test from "node:test";
import { matching, move, only, toggled, tone } from "./asset.ts";

test("general has its own colour, and a name keeps its colour", () => {
  assert.equal(tone("general"), "good");
  assert.notEqual(tone("client_1"), tone("client_2"));
  assert.equal(tone("client_1"), tone("client_1"));
  for (const name of ["client_0", "client_1", "client_99", "made-up"]) assert.match(tone(name), /^asset-[0-3]$/);
});

test("the arrow keys stay in the list", () => {
  assert.equal(move(-1, 1, 3, false), 0);
  assert.equal(move(-1, -1, 3, false), 2);
  assert.equal(move(0, 1, 3, true), 1);
  assert.equal(move(2, 1, 3, true), 2);
  assert.equal(move(0, -1, 3, true), 0);
  assert.equal(move(0, 1, 0, true), -1);
});

test("searching and choosing", () => {
  const all = ["general", "client_1", "client_2"];
  assert.deepEqual(matching(all, " CLIENT "), ["client_1", "client_2"]);
  assert.deepEqual(matching(all, ""), all);
  assert.deepEqual(matching(all, "x"), []);
  assert.deepEqual(toggled(["general"], "client_1"), ["general", "client_1"]);
  assert.deepEqual(toggled(["general", "client_1"], "general"), ["client_1"]);
  assert.deepEqual(only(["general"], "client_1"), ["client_1"]);
  assert.deepEqual(only(["client_1"], "client_1"), []);
});
