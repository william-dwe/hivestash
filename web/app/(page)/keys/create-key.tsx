"use client";

import { unstable_rethrow } from "next/navigation";
import { useEffect, useRef, useState, useTransition } from "react";
import { createKey } from "@/actions";
import Icon from "@/app/component/ui/icons";
import Popup from "@/app/component/ui/popup";
import AccessFields, { type Access } from "./access-fields";
import { general } from "./asset-names";
import { Setup } from "./setup";

function KeyForm({ assets, onMade, onClose }: { assets: string[]; onMade: (name: string, key: string) => void; onClose: () => void }) {
  const [name, setName] = useState("");
  const [access, setAccess] = useState<Access>({ roles: ["reader", "writer"], assets: assets.filter((a) => a === general), sensitive: false });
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
    if (access.roles.length === 0) return setError("Choose at least one role.");
    // An earlier error stays until the answer: without it the popup shrinks, and a second click would land outside and close it.
    sending.current = true;
    start(async () => {
      try {
        const made = await createKey(name, access);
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
      <hr />
      <AccessFields assets={assets} value={access} onChange={setAccess} />
      <hr />
      <div className="buttons">
        <button type="button" className="btn secondary" onClick={onClose}>Cancel</button>
        <button className="btn primary" disabled={busy}>Create key</button>
      </div>
    </form>
  );
}

// One popup from the form to the new key and how to use it.
function CreatePopup({ url, assets, onClose }: { url: string; assets: string[]; onClose: () => void }) {
  const [made, setMade] = useState<{ name: string; value: string }>();
  const key = useRef<HTMLDivElement>(null);
  useEffect(() => { if (made) key.current?.focus(); }, [made]); // the button that had the focus is gone
  return (
    <Popup label={made ? `Key for ${made.name}` : "Create key"} onClose={onClose}>
      {made ? (
        <div ref={key} tabIndex={-1}><Setup {...made} url={url} onClose={onClose} /></div>
      ) : (
        <KeyForm assets={assets} onMade={(name, value) => setMade({ name, value })} onClose={onClose} />
      )}
    </Popup>
  );
}

export default function CreateKey({ url, assets }: { url: string; assets: string[] }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn primary" onClick={() => setOpen(true)}><Icon name="plus" />Create key</button>
      {open && <CreatePopup url={url} assets={assets} onClose={() => setOpen(false)} />}
    </>
  );
}
