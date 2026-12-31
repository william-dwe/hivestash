"use client";

import { useActionState, useState } from "react";
import { createKey, type Made } from "../../actions";

export function Copy({ text }: { text: string }) {
  const [done, setDone] = useState(false);
  return (
    <div className="copy">
      <pre>{text}</pre>
      <button type="button" className="btn quiet small" onClick={() => navigator.clipboard.writeText(text).then(() => setDone(true))}>
        {done ? "Copied" : "Copy"}
      </button>
    </div>
  );
}

export function Confirm({ question, children }: { question: string; children: React.ReactNode }) {
  return (
    <button className="btn quiet small" onClick={(e) => { if (!confirm(question)) e.preventDefault(); }}>{children}</button>
  );
}

export function NewKey({ url }: { url: string }) {
  const [made, create, busy] = useActionState<Made, FormData>(createKey, {});
  return (
    <>
      {made.key && (
        <div className="card made" role="status">
          <strong>Key for {made.name}</strong>
          <p className="meta">Copy it now. It is not shown again.</p>
          <Copy text={made.key} />
          <p className="meta">Claude Code:</p>
          <Copy text={`claude mcp add --transport http hivestash ${url} --header "Authorization: Bearer ${made.key}"`} />
          <p className="meta">Codex, in config.toml, with the key in the HIVESTASH_KEY variable:</p>
          <Copy text={`[mcp_servers.hivestash]\nurl = "${url}"\nbearer_token_env_var = "HIVESTASH_KEY"`} />
        </div>
      )}
      <form action={create} className="card form">
        {made.error && <p className="error">{made.error}</p>}
        <div className="row">
          <input name="name" placeholder="Agent name, such as research-bot" aria-label="Agent name" maxLength={60} required />
          <select name="permission" aria-label="Permission" defaultValue="capture">
            <option value="save">save: add notes only</option>
            <option value="capture">capture: add and read</option>
            <option value="maintain">maintain: everything</option>
          </select>
        </div>
        <label className="check">
          <input type="checkbox" name="sensitive" />
          <span>Also show <b>sensitive</b> notes. The agent's model provider will receive them.</span>
        </label>
        <div><button className="btn" disabled={busy}>Create key</button></div>
      </form>
    </>
  );
}
