import assert from "node:assert/strict";
import test from "node:test";
import { assigned, keyOf, moveOutcome, outcomeFor } from "./assign.ts";

test("every failure says what happened, and none claims success", () => {
  for (const status of ["400", "409", "422", "500", "502", "503", undefined]) {
    const o = outcomeFor(status);
    assert.equal(o.ok, false);
    assert.ok(o.problem.length > 20, status);
  }
  assert.match(outcomeFor("422", '"Tide tables" cites source ab of client_2.').problem, /^Nothing was assigned\. "Tide tables" cites/);
  assert.match(outcomeFor("502").problem, /The rest was/);
  assert.match(outcomeFor(undefined).problem, /not known/);
});

test("a move that failed says so, for one item", () => {
  for (const status of ["400", "409", "422", "500", "502", "503", undefined]) {
    const o = moveOutcome(status);
    assert.equal(o.ok, false);
    assert.doesNotMatch(o.problem, /assigned|the list|The rest/);
    assert.equal(o.stale, status === "422" ? undefined : true);
  }
  assert.match(moveOutcome("422", '"Tide tables" cites source ab of client_2.').problem, /^It was not moved\. "Tide tables" cites/);
  assert.match(moveOutcome(undefined).problem, /not known/);
});

test("a refusal keeps the list, and anything else loads it anew", () => {
  assert.equal(outcomeFor("422").stale, undefined);
  for (const status of ["400", "409", "502", "500", undefined]) assert.equal(outcomeFor(status).stale, true);
});

test("what changed is no longer what was ticked", () => {
  const item = { kind: "wiki", path: "wiki/a.md", version: "1" };
  assert.notEqual(keyOf(item), keyOf({ ...item, version: "2" }));
  assert.equal(assigned(1, "general"), "1 item assigned to general");
  assert.equal(assigned(2, "client_1"), "2 items assigned to client_1");
});
