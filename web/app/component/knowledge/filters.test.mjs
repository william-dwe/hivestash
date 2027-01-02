// node --test runs this with Node's own type stripping (Node 23.6 or newer), so it needs no dependency.
import assert from "node:assert/strict";
import test from "node:test";
import { allState, describe, everyOption, filtered, href, options, read, selected } from "./filters.ts";

const pages = [
  { type: "project", domain: "projects", verification: "unverified" },
  { type: "project", domain: "projects", verification: "verified" },
  { type: "concept", domain: "data-eng", verification: "verified" },
  { type: "entity", domain: "work", verification: "" },
  { type: "", domain: "", verification: "rejected" },
];
const none = { type: [], domain: [], asset: [], review: [] };
const values = (key, sel = none) => options(pages, sel, key).map((o) => [o.value, o.count]);

test("the address gives the selection, one parameter or several", () => {
  assert.deepEqual(read({}), none);
  assert.deepEqual(read({ type: "project", domain: ["work", "projects", "work"], review: "verified" }),
    { ...none, type: ["project"], domain: ["work", "projects"], review: ["verified"] });
  // An empty type is the pages that have none; there is no third review state.
  assert.deepEqual(read({ type: "", review: ["", "nonsense"] }), { ...none, type: [""] });
});

test("or within a column, and between columns", () => {
  assert.equal(filtered(pages, none).length, 5);
  assert.equal(filtered(pages, { ...none, type: ["project", "concept"] }).length, 3);
  assert.equal(filtered(pages, { ...none, type: ["project", "concept"], review: ["verified"] }).length, 2);
  assert.equal(filtered(pages, { ...none, type: ["entity"], review: ["verified"] }).length, 0);
  assert.equal(filtered(pages, { ...none, review: ["unverified"] }).length, 3, "anything not verified is unverified");
  assert.equal(filtered(pages, { ...none, type: [""] }).length, 1);
});

test("counts are of all the results, whatever is selected", () => {
  assert.deepEqual(values("type"), [["project", 2], ["concept", 1], ["entity", 1], ["", 1]]);
  assert.deepEqual(values("type", { ...none, type: ["concept"], domain: ["work"] }), values("type"));
  assert.deepEqual(values("review"), [["verified", 2], ["unverified", 3]]);
});

test("a selected value with no results can still be unticked", () => {
  assert.deepEqual(values("type", { ...none, type: ["decision"] }).find(([v]) => v === "decision"), ["decision", 0]);
});

test("no results and no selection give no options", () => {
  assert.deepEqual(options([], none, "type"), []);
  assert.deepEqual(options([], none, "review"), []);
});

test("All is all, some or none, and everything ticked is no filter", () => {
  const all = options(pages, none, "domain").map((o) => o.value);
  assert.equal(allState(all, new Set(all)), "all");
  assert.equal(allState(all, new Set(["work"])), "some");
  assert.equal(allState(all, new Set()), "none");
  assert.deepEqual(selected(all, new Set(all)), []);
  assert.deepEqual(selected(all, new Set(["work"])), ["work"]);
});

test("the address keeps the search and every value", () => {
  assert.equal(href("/kb/wiki", "", none), "/kb/wiki");
  const sel = { type: ["project", ""], domain: ["a&b,c"], asset: ["client_1"], review: ["verified"] };
  const url = new URL(href("/kb/wiki", "tide pool", sel), "http://made.up");
  assert.equal(url.searchParams.get("q"), "tide pool");
  const back = read({ type: url.searchParams.getAll("type"), domain: url.searchParams.getAll("domain"), asset: url.searchParams.getAll("asset"), review: url.searchParams.getAll("review") });
  assert.deepEqual(back, sel);
});

test("the label of an active filter names its values", () => {
  assert.equal(describe("type", ["project", ""]), "Type: Project, (none)");
  assert.equal(describe("domain", ["data-eng"]), "Domain: data-eng");
});

test("the asset filter also finds what has none", () => {
  const notes = [{ type: "", domain: "", verification: "", asset: "general" }, { type: "", domain: "", verification: "", asset: "client_1" }, { type: "", domain: "", verification: "" }];
  assert.equal(filtered(notes, { ...none, asset: ["client_1"] }).length, 1);
  assert.equal(filtered(notes, { ...none, asset: [""] }).length, 1);
  assert.equal(describe("asset", ["client_1", ""]), "Asset: client_1, (none)");
  // A page without the other columns ignores them in the address and offers only its own.
  assert.deepEqual(read({ type: "project", asset: "general" }, ["asset"]), { ...none, asset: ["general"] });
  assert.deepEqual(Object.keys(everyOption(notes, none, ["asset"])), ["asset"]);
});
