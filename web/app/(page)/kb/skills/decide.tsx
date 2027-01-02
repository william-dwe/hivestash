"use client";

// Follows a decision from the press to what came of it. Without JavaScript none of this runs and the
// forms post as they are.
import { useRouter, unstable_rethrow } from "next/navigation";
import { createContext, startTransition, useContext, useEffect, useRef, useState, useTransition } from "react";
import { decideSkill } from "@/actions";
import Confirm from "@/app/component/ui/confirm";
import Select from "@/app/component/ui/select";
import { useFeedback } from "@/app/component/ui/feedback";
import { createDecision, errors, notice, words, type Phase, type Verb } from "./decision";
import { Cancel } from "./review";

const DONE_MS = 750; // how long the green button stays before the popup closes

const Context = createContext<{
  phase: Phase; returned: boolean; submit: (e: React.FormEvent<HTMLFormElement>) => void; again: (load: () => void) => void;
  asset: string; choose: (asset: string) => void;
} | null>(null);
const useDecision = () => useContext(Context)!;

// Whether a popup must stay as it is.
export function useBusy() {
  const at = useContext(Context)?.phase.at;
  return at === "working" || at === "done";
}

// Whether the choices are back after Review again, which took the focused button away.
export const useReturned = () => useContext(Context)?.returned ?? false;

// One skill's decisions: all the buttons inside share it, so that only one thing happens.
export function Decision({ name, neverApproved, children }: { name: string; neverApproved?: boolean; children: React.ReactNode }) {
  const router = useRouter();
  const feedback = useFeedback();
  const [phase, setPhase] = useState<Phase>({ at: "idle" });
  const [asset, choose] = useState("");
  const [decision] = useState(() => createDecision(setPhase));
  const root = useRef<HTMLDivElement>(null);
  const here = useRef(true);
  const returned = useRef(false); // Review again was pressed

  // The browser's Back button can take all this away while the answer is still out, and Next then
  // never delivers it. Say that it is not known rather than nothing.
  useEffect(() => {
    here.current = true;
    return () => {
      here.current = false;
      if (decision.phase().at === "working") {
        feedback.show({ title: `${name}: not confirmed`, detail: "You left before it finished. Reload to see what happened.", bad: true });
      }
    };
  }, []);

  async function submit(e: React.FormEvent<HTMLFormElement>) {
    e.preventDefault();
    const verb = (e.nativeEvent as SubmitEvent).submitter?.dataset.verb as Verb | undefined;
    if (!verb || decision.phase().at !== "idle") return;
    const form = new FormData(e.currentTarget); // now, while nothing is locked yet
    feedback.clear();
    let ok;
    try {
      ok = await decision.run(verb, async () => {
        try {
          return await decideSkill(verb, form);
        } catch (err) {
          unstable_rethrow(err); // a redirect to sign-in must still happen
          return { ok: false, problem: "unknown" };
        }
      });
    } catch {
      return; // the redirect, which Next is already following
    }
    if (!ok) {
      // With the popup gone, the reason goes where it can still be read.
      const failed = decision.phase();
      if (!here.current && failed.at === "failed") {
        const what = failed.problem === "unknown" ? "confirmed" : words[verb].done.toLowerCase();
        feedback.show({ title: `${name}: not ${what}`, detail: errors[failed.problem], bad: true });
      }
      return;
    }
    await new Promise((r) => setTimeout(r, DONE_MS));
    feedback.show(notice(verb, name, neverApproved), verb === "approve" ? name : "");
    if (!here.current) return router.refresh();
    // The one on top first. Closing the review popup also takes its address away, which loads the list anew.
    const open = [...root.current!.querySelectorAll("dialog[open]")].reverse() as HTMLDialogElement[];
    const review = open.some((d) => d.classList.contains("review"));
    open.forEach((d) => d.close());
    if (!review) startTransition(() => router.refresh());
  }

  const again = (load: () => void) => { returned.current = true; decision.again(load); };
  return <Context value={{ phase, returned: returned.current, submit, again, asset, choose }}><div ref={root} className="contents">{children}</div></Context>;
}

export function DecisionForm(props: React.ComponentProps<"form">) {
  return <form {...props} onSubmit={useDecision().submit} />;
}

// A button that decides. It shows its own progress and locks when another one was pressed.
export function Press({ verb, className, children, ...props }: React.ComponentProps<"button"> & { verb: Verb }) {
  const { phase, asset } = useDecision();
  const busy = useBusy();
  const missing = verb === "approve" && asset === "";
  const mine = busy && "verb" in phase && phase.verb === verb;
  const done = mine && phase.at === "done";
  return (
    // The pressed one is not disabled, which would drop the focus; a second press is ignored.
    <button {...props} data-verb={verb} className={done ? `${className} done` : className} disabled={missing || (busy && !mine)} aria-disabled={mine || undefined}>
      {!mine ? children : done ? `✓ ${words[verb].done}` : <><span className="spin" aria-hidden="true" />{words[verb].working}</>}
    </button>
  );
}

// What must not be changed once a button is pressed.
export function Lock({ children }: { children: React.ReactNode }) {
  const at = useDecision().phase.at;
  return <fieldset disabled={at !== "idle"}>{children}</fieldset>;
}

// The asset of a skill, which the owner has to choose: nothing is chosen for them.
export function AssetChoice({ assets }: { assets: string[] }) {
  const { asset, choose } = useDecision();
  return (
    <label className="field asset-choice">Asset
      <Select name="asset" required value={asset} onChange={(e) => choose(e.target.value)}>
        <option value="">Choose an asset</option>
        {assets.map((a) => <option key={a} value={a}>{a}</option>)}
      </Select>
      <small className="muted">
        {assets.length > 0 ? "Only agents that hold it can load the skill." : "The config of your hivestash-db lists no assets. Add them there first."}
      </small>
    </label>
  );
}

// The ways to decide on what is shown. After a failure that is out of date, so they go.
export function Choices({ children }: { children: React.ReactNode }) {
  return useDecision().phase.at === "failed" ? null : children;
}

// Why it did not work, inside the review, with the way to load what is there now.
export function Failed() {
  const { phase, again } = useDecision();
  const router = useRouter();
  const [loading, start] = useTransition();
  if (phase.at !== "failed") return null;
  return (
    <div className="stack">
      <p className="alert" role="alert">{errors[phase.problem]}</p>
      <div className="buttons">
        <Cancel label="Close" />
        {/* Not disabled while it loads, which would drop the focus. */}
        <button type="button" autoFocus className={loading ? "btn primary dim" : "btn primary"} aria-disabled={loading || undefined}
          onClick={() => { if (!loading) start(() => again(() => router.refresh())); }}>
          Review again
        </button>
      </div>
    </div>
  );
}

// Confirm for Remove. From the list it also holds the reason of a failure.
export function RemoveConfirm({ title, text, children }: { title: string; text: string; children: React.ReactNode }) {
  const { phase, again } = useDecision();
  const router = useRouter();
  return (
    <Confirm title={title} text={text} action="Remove" busy={useBusy()}
      error={phase.at === "failed" ? errors[phase.problem] : undefined}
      onClose={() => startTransition(() => again(() => router.refresh()))}
      submit={<Press verb="remove" className="btn danger">Remove</Press>}>
      {children}
    </Confirm>
  );
}
