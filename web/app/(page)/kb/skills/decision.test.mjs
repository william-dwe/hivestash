import assert from "node:assert/strict";
import test from "node:test";
import { createDecision, errors, notice, problemFor } from "./decision.ts";

const verbs = ["approve", "reject", "remove"];

// Every outcome of the panel API, as decide() sees it: null is a 404, undefined is anything without a status.
test("each outcome maps to its message", () => {
  for (const verb of verbs) {
    const remove = verb === "remove";
    assert.equal(problemFor(verb, null), "changed");
    assert.equal(problemFor(verb, "409"), "changed");
    assert.equal(problemFor(verb, "423"), remove ? "keptremove" : "kept");
    assert.equal(problemFor(verb, "502"), remove ? "notdeleted" : "notrecorded");
    for (const status of ["400", "403", "429", "500", "503"]) assert.equal(problemFor(verb, status), "failed");
    assert.equal(problemFor(verb, undefined), "unknown"); // no answer at all
  }
  for (const key of ["changed", "notrecorded", "notdeleted", "kept", "keptremove", "failed", "unknown"]) assert.ok(errors[key], key);
});

test("a lost answer does not claim that nothing was saved", () => {
  assert.equal(errors.unknown, "It is not known whether that was saved. Check the list before trying again.");
  assert.equal(errors.failed, "That could not be saved. Check the list below before trying again.");
});

test("success is worded for what was done", () => {
  assert.deepEqual(notice("approve", "tidy-notes"), { title: "tidy-notes approved", detail: "Agents can load it now", good: true });
  assert.deepEqual(notice("reject", "tidy-notes"), { title: "tidy-notes rejected", detail: "Nothing changed for agents", good: false });
  assert.deepEqual(notice("remove", "tidy-notes"), { title: "tidy-notes removed", detail: "Agents can no longer load it", good: false });
  // Agents never loaded a folder nobody approved.
  assert.deepEqual(notice("remove", "tidy-notes", true), { title: "tidy-notes removed", detail: "Its files were deleted from the knowledge base", good: false });
});

test("no success on any failure or unknown result", async () => {
  const answers = [{ ok: false, problem: "changed" }, { ok: false, problem: "notrecorded" }, { ok: false, problem: "notdeleted" },
    { ok: false, problem: "kept" }, { ok: false, problem: "keptremove" }, { ok: false, problem: "failed" },
    { ok: false }, { ok: "true" }, {}, undefined, null, "ok"];
  for (const answer of answers) {
    const d = createDecision();
    assert.equal(await d.run("approve", async () => answer), false, JSON.stringify(answer));
    assert.equal(d.phase().at, "failed", JSON.stringify(answer));
    // What does not say which problem it was is no answer.
    assert.equal(d.phase().problem, answer?.problem ?? "unknown", JSON.stringify(answer));
  }
  const d = createDecision();
  await assert.rejects(d.run("approve", async () => { throw new Error("redirect"); }));
  assert.notEqual(d.phase().at, "done"); // a redirect to sign-in is passed on, never shown as success
});

test("a double press sends one request", async () => {
  const seen = [];
  const d = createDecision((p) => seen.push(p.at));
  let sent = 0, answer;
  const send = () => { sent++; return new Promise((r) => { answer = r; }); };
  const first = d.run("approve", send);
  assert.equal(await d.run("approve", send), false);
  assert.equal(await d.run("reject", send), false);
  assert.equal(sent, 1);
  answer({ ok: true });
  assert.equal(await first, true);
  assert.equal(await d.run("approve", send), false); // nor while the success is on show
  assert.equal(sent, 1);
  assert.deepEqual(seen, ["working", "done"]);
});

test("review again after changed takes a fresh token and never resubmits the old one", async () => {
  const sent = [];
  let token = "old";
  const d = createDecision();
  const press = (shown) => d.run("approve", async () => { sent.push(shown); return shown === "old" ? { ok: false, problem: "changed" } : { ok: true }; });
  await press(token);
  await press(token); // the refused token stays refused
  assert.deepEqual(sent, ["old"]);
  d.again(() => { token = "fresh"; }); // loads, and sends nothing
  assert.equal(d.phase().at, "idle");
  assert.deepEqual(sent, ["old"]);
  await press(token);
  assert.deepEqual(sent, ["old", "fresh"]);
});

test("only a failure can be reviewed again", async () => {
  const d = createDecision();
  let loads = 0;
  d.again(() => loads++);
  await d.run("reject", async () => ({ ok: true }));
  d.again(() => loads++);
  assert.equal(loads, 0);
  assert.equal(d.phase().at, "done");
});
