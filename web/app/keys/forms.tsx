"use client";

import { useActionState, useEffect, useRef, useState } from "react";
import { createKey, type Made } from "../../actions";
import Icon from "../icons";

export function Secret({ value }: { value: string }) {
  const [done, setDone] = useState(false);
  return (
    <div className="secret">
      <pre>{value}</pre>
      <button type="button" className="btn ghost icon" aria-label={done ? "Copied" : "Copy"} title={done ? "Copied" : "Copy"}
        onClick={() => navigator.clipboard.writeText(value).then(() => setDone(true))}>
        <Icon name={done ? "check" : "copy"} />
      </button>
    </div>
  );
}

// A button that asks in a popup before its form is sent.
export function Confirm({ title, text, action, children }: { title: string; text: string; action: string; children: React.ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <>
      <button type="button" className="btn danger small" onClick={() => dialog.current?.showModal()}>{children}</button>
      <dialog ref={dialog} className="dialog" aria-label={title}>
        <div className="stack">
          <h3>{title}</h3>
          <p>{text}</p>
          <div className="buttons">
            <button type="button" autoFocus className="btn secondary" onClick={() => dialog.current?.close()}>Cancel</button>
            <button className="btn danger">{action}</button>
          </div>
        </div>
      </dialog>
    </>
  );
}

// The new key, shown once. Escape does not close it: the key would be lost.
function Shown({ made, url, onDone }: { made: Made & { key: string }; url: string; onDone: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = dialog.current!;
    d.showModal();
    // A second Escape would close it even though the first is refused.
    const keep = (e: KeyboardEvent) => e.key === "Escape" && e.preventDefault();
    document.addEventListener("keydown", keep);
    return () => {
      document.removeEventListener("keydown", keep);
      d.close();
    };
  }, []);
  return (
    <dialog ref={dialog} className="dialog made" aria-label={`Key for ${made.name}`} onCancel={(e) => e.preventDefault()}>
      <div className="stack">
        <div>
          <h3>Key for {made.name}</h3>
          <p>It is shown only this once.</p>
          <Secret value={made.key} />
        </div>
        <div>
          <p className="muted">Claude Code</p>
          <Secret value={`claude mcp add --transport http hivestash ${url} --header "Authorization: Bearer ${made.key}"`} />
        </div>
        <div>
          <p className="muted">Codex, in config.toml, with the key in the HIVESTASH_KEY variable</p>
          <Secret value={`[mcp_servers.hivestash]\nurl = "${url}"\nbearer_token_env_var = "HIVESTASH_KEY"`} />
        </div>
        <div className="buttons"><button type="button" className="btn primary" onClick={onDone}>I have copied it</button></div>
      </div>
    </dialog>
  );
}

export function CreateKey({ url }: { url: string }) {
  const [made, create, busy] = useActionState<Made, FormData>(createKey, {});
  const [seen, setSeen] = useState("");
  return (
    <>
      <form action={create} className="inline-form">
        <input name="name" placeholder="Agent name" aria-label="Agent name" maxLength={60} required />
        <select name="permission" aria-label="Permission of the new key" defaultValue="capture">
          <option value="save">save: add notes only</option>
          <option value="capture">capture: add and read</option>
          <option value="maintain">maintain: everything</option>
        </select>
        <label className="switch" title="The agent's model provider will receive them">
          <input type="checkbox" role="switch" name="sensitive" />sensitive notes
        </label>
        <button className="btn primary" disabled={busy}><Icon name="plus" />Create key</button>
      </form>
      {made.error && <p className="alert" role="alert">{made.error}</p>}
      {made.key && made.key !== seen && <Shown made={{ ...made, key: made.key }} url={url} onDone={() => setSeen(made.key!)} />}
    </>
  );
}
