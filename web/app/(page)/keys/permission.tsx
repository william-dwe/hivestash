"use client";

import { useRef, useState } from "react";
import { setPermission } from "@/actions";
import Select from "@/app/component/ui/select";

const choices = {
  save: "save: add notes only",
  capture: "capture: add and read",
  "capture+sensitive": "capture + sensitive notes",
  maintain: "maintain: capture for now",
  "maintain+sensitive": "maintain + sensitive notes",
};

export type Choice = keyof typeof choices;

// What the server lets a key do (server/internal/entity/agent.go). Maintain has no tools of its own yet.
export const allows: Record<Choice, string> = {
  save: "Adds notes. Cannot search or read anything.",
  capture: "Adds notes. Searches and reads all but sensitive ones.",
  "capture+sensitive": "Adds notes. Searches and reads all, sensitive ones too.",
  maintain: "For now the same as capture, without sensitive notes.",
  "maintain+sensitive": "For now the same as capture, with sensitive notes.",
};

export function Permission({ label, value, onChange, describedBy }: {
  label?: string; value: string; onChange: (next: Choice) => void; describedBy?: string;
}) {
  return (
    <Select name="permission" aria-label={label} aria-describedby={describedBy} defaultValue={value} onChange={(e) => onChange(e.target.value as Choice)}>
      {Object.entries(choices).map(([v, text]) => <option key={v} value={v}>{text}</option>)}
    </Select>
  );
}

// Choosing another permission asks first, and is put back if refused.
export function ChangePermission({ client, name, value }: { client: string; name: string; value: string }) {
  const form = useRef<HTMLFormElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const [next, setNext] = useState(value as Choice);
  return (
    <form ref={form} action={setPermission}>
      <input type="hidden" name="client" value={client} />
      <Permission label={`Permission of ${name}`} value={value} onChange={(v) => { setNext(v); dialog.current?.showModal(); }} />
      <dialog ref={dialog} className="dialog" aria-label={`Change what ${name} may do?`} onClose={() => form.current?.reset()}>
        <div className="stack">
          <h3>Change what {name} may do?</h3>
          <p>From its next request: <strong>{choices[next]}</strong>.</p>
          <div className="buttons">
            <button type="button" autoFocus className="btn secondary" onClick={() => dialog.current?.close()}>Cancel</button>
            <button type="button" className="btn primary" onClick={() => { form.current?.requestSubmit(); }}>Change</button>
          </div>
        </div>
      </dialog>
    </form>
  );
}
