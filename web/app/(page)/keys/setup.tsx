"use client";

import { useEffect, useRef, useState } from "react";
import Icon from "@/app/component/ui/icons";
import Secret from "@/app/component/ui/secret";

type Connection = { name: string; value: string; url: string };

function Claude({ value, url }: Connection) {
  return (
    <div>
      <p className="muted">Run this in a terminal. It works in all your projects.</p>
      <Secret what="the Claude Code command" value={`claude mcp add --scope user --transport http hivestash ${url} --header "Authorization: Bearer ${value}"`} />
    </div>
  );
}

// Codex reads the key from a variable. The command adds it to ~/.zshrc or ~/.bashrc, whichever
// shell is in use, on a line of its own; the last line counts, so a newer key replaces an older one.
function Codex({ value, url }: Connection) {
  return (
    <>
      <div>
        <p className="muted">1. Run this in a terminal (zsh or bash). It keeps the key in HIVESTASH_KEY.</p>
        <Secret what="the command for the key" value={`printf '\\nexport HIVESTASH_KEY=%s\\n' ${value} >> ~/.\${SHELL##*/}rc`} />
      </div>
      <div>
        <p className="muted">2. Add this at the end of ~/.codex/config.toml, unless it is there already.</p>
        <Secret what="the Codex settings" value={`[mcp_servers.hivestash]\nurl = "${url}"\nbearer_token_env_var = "HIVESTASH_KEY"`} />
      </div>
      <p className="muted">3. Open a new terminal and start Codex there.</p>
    </>
  );
}

const agents = { "Claude Code": Claude, Codex };

// A key and how to connect an agent with it, one agent at a time. Shown after a key is made and by Setup.
export function SetupPopup({ onClose, ...connection }: Connection & { onClose: () => void }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const outside = useRef(false); // whether the press began on the backdrop, so that selecting text never closes it
  const [agent, setAgent] = useState<keyof typeof agents>("Claude Code");
  const Steps = agents[agent];
  useEffect(() => {
    const d = dialog.current!;
    d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog ref={dialog} className="dialog made" aria-label={`Key for ${connection.name}`} onClose={onClose}
      onMouseDown={(e) => {
        const b = e.currentTarget.getBoundingClientRect();
        outside.current = e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom;
      }}
      onClick={(e) => { if (outside.current && e.target === e.currentTarget) e.currentTarget.close(); }}>
      <div className="stack">
        <div>
          <h3>Key for {connection.name}</h3>
          <p className="muted">You can open this again with Setup in the list of keys.</p>
          <Secret what="the key" value={connection.value} />
        </div>
        <div className="segmented" role="group" aria-label="Agent to set up">
          {(Object.keys(agents) as (keyof typeof agents)[]).map((a) => (
            <button key={a} type="button" aria-pressed={a === agent} onClick={() => setAgent(a)}>{a}</button>
          ))}
        </div>
        <Steps {...connection} />
        <div className="buttons"><button type="button" className="btn primary" onClick={() => dialog.current?.close()}>Done</button></div>
      </div>
    </dialog>
  );
}

export function SetupButton(connection: Connection) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn secondary small" aria-label={`Setup for ${connection.name}`} onClick={() => setOpen(true)}>
        <Icon name="link" />Setup
      </button>
      {open && <SetupPopup {...connection} onClose={() => setOpen(false)} />}
    </>
  );
}
