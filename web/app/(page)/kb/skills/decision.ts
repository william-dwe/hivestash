// What an approve, reject or remove came to, and how it is said. No React here, so that it can be tested.
export type Verb = "approve" | "reject" | "remove";

export const errors = {
  changed: "It changed after you opened it, so nothing was done. Review it again.",
  notrecorded: "The files were committed, but the approval was not recorded, so agents cannot load this version. Review and approve it again.",
  notdeleted: "Agents can no longer load the skill, but its files could not be deleted. Remove it again.",
  kept: "Nothing was changed: the skill's folder holds changes that are not committed, which this would destroy. Commit or discard them, then approve again.",
  keptremove: "Agents can no longer load the skill. No file was deleted: its folder holds changes that are not committed. Commit or discard them, then remove it again from its review.",
  failed: "That could not be saved. Check the list below before trying again.",
  unknown: "It is not known whether that was saved. Check the list before trying again.",
};
export type Problem = keyof typeof errors;
export type Outcome = { ok: true } | { ok: false; problem: Problem };

// The status is the panel API's: null for its 404, undefined when no answer came from it.
export function problemFor(verb: Verb, status: string | null | undefined): Problem {
  if (status === null || status === "409") return "changed";
  if (status === "423") return verb === "remove" ? "keptremove" : "kept";
  // 502 is a decision that got half way.
  if (status === "502") return verb === "remove" ? "notdeleted" : "notrecorded";
  return status === undefined ? "unknown" : "failed";
}

export const words = {
  approve: { working: "Approving…", done: "Approved" },
  reject: { working: "Rejecting…", done: "Rejected" },
  remove: { working: "Removing…", done: "Removed" },
};

export type Notice = { title: string; detail: string; good: boolean };

export function notice(verb: Verb, name: string, neverApproved = false): Notice {
  const detail = {
    approve: "Agents can load it now",
    reject: "Nothing changed for agents",
    remove: neverApproved ? "Its files were deleted from the knowledge base" : "Agents can no longer load it",
  }[verb];
  return { title: `${name} ${words[verb].done.toLowerCase()}`, detail, good: verb === "approve" };
}

export type Phase = { at: "idle" } | { at: "working" | "done"; verb: Verb } | { at: "failed"; verb: Verb; problem: Problem };

// One decision at a time. It starts only from idle: a second press sends nothing, and after a failure
// only again() leads back, once what is shown has been loaded anew.
export function createDecision(changed: (p: Phase) => void = () => {}) {
  let phase: Phase = { at: "idle" };
  const to = (next: Phase) => changed((phase = next));
  return {
    phase: () => phase,
    // True only for a confirmed success. What send throws is a redirect, and is passed on.
    async run(verb: Verb, send: () => Promise<Outcome>) {
      if (phase.at !== "idle") return false;
      to({ at: "working", verb });
      const outcome = await send();
      if (outcome?.ok === true) {
        to({ at: "done", verb });
        return true;
      }
      const problem = outcome?.problem;
      to({ at: "failed", verb, problem: problem && Object.hasOwn(errors, problem) ? problem : "unknown" });
      return false;
    },
    again(load: () => void) {
      if (phase.at !== "failed") return;
      to({ at: "idle" });
      load();
    },
  };
}
