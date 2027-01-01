"use client";

import { unstable_rethrow } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import { createKey } from "@/actions";
import Icon from "@/app/component/ui/icons";
import Popup from "@/app/component/ui/popup";
import { allows, Permission, type Choice } from "./permission";
import { Setup } from "./setup";

function KeyForm({ onMade, onClose }: { onMade: (name: string, key: string) => void; onClose: () => void }) {
  const [name, setName] = useState("");
  const [permission, setPermission] = useState<Choice>("capture");
  const [error, setError] = useState("");
  const [busy, start] = useTransition();
  const sending = useRef(false); // busy is a moment late for a double click
  const field = useRef<HTMLInputElement>(null);

  function refuse(text: string) {
    setError(text);
    field.current?.focus();
  }

  function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current) return;
    // An earlier error stays until the answer: without it the popup shrinks, and a second click would land outside and close it.
    sending.current = true;
    start(async () => {
      try {
        const made = await createKey(name, permission);
        if (made.key) onMade(name.trim(), made.key);
        else refuse(made.error ?? "The key was not created.");
      } catch (e) {
        unstable_rethrow(e); // a redirect to sign-in must still happen
        refuse("Cannot reach Hivestash. Try again in a moment.");
      } finally {
        sending.current = false;
      }
    });
  }

  return (
    <form className="stack" onSubmit={save}>
      <h3>Create key</h3>
      {error && <p className="alert" role="alert">{error}</p>}
      <label className="field">Name
        {/* The browser's own message goes away by itself, so the popup shows it instead. */}
        <input ref={field} name="name" value={name} onChange={(e) => setName(e.target.value)} placeholder="new-key-name" maxLength={60} required
          autoComplete="off" autoCapitalize="none" spellCheck={false}
          onInvalid={(e) => { e.preventDefault(); refuse("Enter a name."); }} />
      </label>
      <div>
        <label className="field">Permission
          <Permission value={permission} onChange={setPermission} describedBy="allows" />
        </label>
        <p id="allows" className="muted hint" aria-live="polite">{allows[permission]}</p>
      </div>
      <div className="buttons">
        <button type="button" className="btn secondary" onClick={onClose}>Cancel</button>
        <button className="btn primary" disabled={busy}>Create key</button>
      </div>
    </form>
  );
}

// One popup from the form to the new key and how to use it.
function CreatePopup({ url, onClose }: { url: string; onClose: () => void }) {
  const [made, setMade] = useState<{ name: string; value: string }>();
  const key = useRef<HTMLDivElement>(null);
  useEffect(() => { if (made) key.current?.focus(); }, [made]); // the button that had the focus is gone
  return (
    <Popup label={made ? `Key for ${made.name}` : "Create key"} onClose={onClose}>
      {made ? (
        <div ref={key} tabIndex={-1}><Setup {...made} url={url} onClose={onClose} /></div>
      ) : (
        <KeyForm onMade={(name, value) => setMade({ name, value })} onClose={onClose} />
      )}
    </Popup>
  );
}

export default function CreateKey({ url }: { url: string }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn primary" onClick={() => setOpen(true)}><Icon name="plus" />Create key</button>
      {open && <CreatePopup url={url} onClose={() => setOpen(false)} />}
    </>
  );
}
