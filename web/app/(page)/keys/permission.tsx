"use client";

import { useRef, useState } from "react";
import { setPermission } from "@/actions";

const choices = {
  save: "save: add notes only",
  capture: "capture: add and read",
  "capture+sensitive": "capture + sensitive notes",
  maintain: "maintain: everything",
  "maintain+sensitive": "maintain + sensitive notes",
};

export function Permission({ label, value, onChange }: { label: string; value: string; onChange?: (next: string) => void }) {
  return (
    <select name="permission" aria-label={label} defaultValue={value} onChange={onChange && ((e) => onChange(e.target.value))}>
      {Object.entries(choices).map(([v, text]) => <option key={v} value={v}>{text}</option>)}
    </select>
  );
}

// Choosing another permission asks first, and is put back if refused.
export function ChangePermission({ client, name, value }: { client: string; name: string; value: string }) {
  const form = useRef<HTMLFormElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const [next, setNext] = useState(value);
  return (
    <form ref={form} action={setPermission}>
      <input type="hidden" name="client" value={client} />
      <Permission label={`Permission of ${name}`} value={value} onChange={(v) => { setNext(v); dialog.current?.showModal(); }} />
      <dialog ref={dialog} className="dialog" aria-label={`Change what ${name} may do?`} onClose={() => form.current?.reset()}>
        <div className="stack">
          <h3>Change what {name} may do?</h3>
          <p>From its next request: <strong>{choices[next as keyof typeof choices]}</strong>.</p>
          <div className="buttons">
            <button type="button" autoFocus className="btn secondary" onClick={() => dialog.current?.close()}>Cancel</button>
            <button type="button" className="btn primary" onClick={() => { form.current?.requestSubmit(); }}>Change</button>
          </div>
        </div>
      </dialog>
    </form>
  );
}
