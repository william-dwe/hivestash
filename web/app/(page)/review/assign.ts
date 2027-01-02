// What giving items an asset came to, and how it is said. No React here, so that it can be tested.
export type Outcome = { ok: true } | { ok: false; problem: string; stale?: boolean };

// The status is the panel API's, or undefined when no answer came from it. Why is its own reason,
// such as a page that cites another asset's source.
export function outcomeFor(status: string | undefined, why?: string): Outcome {
  switch (status) {
    case "422": return { ok: false, problem: `Nothing was assigned. ${why ?? "One of them cannot have that asset."}` };
    case "409": return { ok: false, stale: true, problem: "Nothing was assigned: something changed after this list was loaded. Look at it again." };
    case "400": return { ok: false, stale: true, problem: "Nothing was assigned: that asset is no longer in the config." };
    // The commit was made, but the approvals of skills are kept elsewhere.
    case "502": return { ok: false, stale: true, problem: "A skill could not be assigned. The rest was. Assign what is left again." };
    case undefined: return { ok: false, stale: true, problem: "It is not known whether that was saved. Check the list before trying again." };
  }
  return { ok: false, stale: true, problem: "That could not be saved. Check the list before trying again." };
}

// The same for one item that is moved from its page.
export function moveOutcome(status: string | undefined, why?: string): Outcome {
  switch (status) {
    case "422": return { ok: false, problem: `It was not moved. ${why ?? "It cannot have that asset."}` };
    case "409": return { ok: false, stale: true, problem: "It was not moved: it changed after this page was loaded. Close this and look at it again." };
    case "400": return { ok: false, stale: true, problem: "It was not moved: that asset is no longer in the config." };
    case undefined: return { ok: false, stale: true, problem: "It is not known whether it was moved. Close this and look at its asset before trying again." };
  }
  return { ok: false, stale: true, problem: "It could not be moved. Close this and look at its asset before trying again." };
}

export const kinds = { wiki: "Wiki page", note: "Inbox note", raw: "Raw note", skill: "Skill" };
export type Kind = keyof typeof kinds;
export type Item = { kind: Kind; path: string; version: string };

// Two things may share a title or an id, but not a path. A changed one is no longer what was ticked.
export const keyOf = (i: Item) => `${i.path} ${i.version}`;

export const assigned = (n: number, asset: string) => `${n} ${n === 1 ? "item" : "items"} assigned to ${asset}`;
