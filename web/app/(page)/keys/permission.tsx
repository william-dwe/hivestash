"use client";

import { useRef, useState } from "react";
import { setPermission } from "@/actions";
import Select from "@/app/component/ui/select";

// The words the owner picks from. "save" is offered only to a key that already has it.
const choices = {
  read: "Read only",
  "read+sensitive": "Read only + sensitive notes",
  capture: "Read and write",
  "capture+sensitive": "Read and write + sensitive notes",
  save: "Only add notes",
};

type Choice = keyof typeof choices;

// Choosing another permission asks first, and is put back if refused.
export function ChangePermission({ client, name, value }: { client: string; name: string; value: string }) {
  const form = useRef<HTMLFormElement>(null);
  const dialog = useRef<HTMLDialogElement>(null);
  const [next, setNext] = useState(value as Choice);
  return (
    <form ref={form} action={setPermission}>
      <input type="hidden" name="client" value={client} />
      <Select name="permission" aria-label={`Permission of ${name}`} defaultValue={value} onChange={(e) => { setNext(e.target.value as Choice); dialog.current?.showModal(); }}>
        {Object.entries(choices).filter(([v]) => v !== "save" || value === "save").map(([v, text]) => <option key={v} value={v}>{text}</option>)}
      </Select>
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
