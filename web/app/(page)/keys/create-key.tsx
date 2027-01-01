"use client";

import { useActionState, useEffect, useRef, useState } from "react";
import { createKey, type Made } from "@/actions";
import Icon from "@/app/component/ui/icons";
import Secret from "@/app/component/ui/secret";
import { Permission } from "./permission";

// The new key and how to use it. Escape does not close it, so a stray press does not lose the commands.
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
          <p>You can show and copy it again later, in the list of agent keys.</p>
          <Secret value={made.key} />
        </div>
        <div>
          <p className="muted">Claude Code, for all your projects</p>
          <Secret value={`claude mcp add --scope user --transport http hivestash ${url} --header "Authorization: Bearer ${made.key}"`} />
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

export default function CreateKey({ url }: { url: string }) {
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
