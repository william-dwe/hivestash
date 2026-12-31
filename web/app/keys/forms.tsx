"use client";

import { useActionState, useEffect, useRef, useState } from "react";
import { createKey, setPermission, type Made } from "../../actions";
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

// A key in a row: masked until asked for, as in Hivellama.
export function KeyValue({ name, value }: { name: string; value: string }) {
  const [shown, setShown] = useState(false);
  const [done, setDone] = useState(false);
  return (
    <div className="keybox">
      <code>{shown ? value : `${value.slice(0, 8)}${"•".repeat(12)}${value.slice(-4)}`}</code>
      <button type="button" className="btn ghost icon" aria-label={`${shown ? "Hide" : "Show"} the key of ${name}`}
        title={shown ? "Hide" : "Show"} onClick={() => setShown(!shown)}>
        <Icon name="eye" />
      </button>
      <button type="button" className="btn ghost icon" aria-label={`Copy the key of ${name}`} title={done ? "Copied" : "Copy"}
        onClick={() => navigator.clipboard.writeText(value).then(() => setDone(true), () => setShown(true))}>
        <Icon name={done ? "check" : "copy"} />
      </button>
    </div>
  );
}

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

// A button that asks in a popup before its form is sent.
export function Confirm({ title, text, action, tone = "danger", children }: {
  title: string; text: string; action: string; tone?: "danger" | "primary"; children: React.ReactNode;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  return (
    <>
      <button type="button" className={`btn ${tone} small`} onClick={() => dialog.current?.showModal()}>{children}</button>
      <dialog ref={dialog} className="dialog" aria-label={title}>
        <div className="stack">
          <h3>{title}</h3>
          <p>{text}</p>
          <div className="buttons">
            <button type="button" autoFocus className="btn secondary" onClick={() => dialog.current?.close()}>Cancel</button>
            <button className={`btn ${tone}`}>{action}</button>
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
      <form action={create} className="inline-form end">
        <input name="name" placeholder="new-key-name" aria-label="New key name" maxLength={60} required />
        <Permission label="Permission of the new key" value="capture" />
        <button className="btn primary" disabled={busy}><Icon name="plus" />Create key</button>
      </form>
      {made.error && <p className="alert" role="alert">{made.error}</p>}
      {made.key && made.key !== seen && <Shown made={{ ...made, key: made.key }} url={url} onDone={() => setSeen(made.key!)} />}
    </>
  );
}
