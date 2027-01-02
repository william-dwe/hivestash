"use client";

import { useRef } from "react";
import { useHold } from "./popup";

// A button that asks in a popup before its form is sent. Whoever follows the sending gives its own
// submit button, holds the popup open while busy, and says what went wrong.
export default function Confirm({ title, text, action, tone = "danger", children, submit, busy = false, error, onClose }: {
  title: string; text: string; action: string; tone?: "danger" | "primary"; children: React.ReactNode;
  submit?: React.ReactNode; busy?: boolean; error?: string; onClose?: () => void;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  useHold(dialog, busy);
  return (
    <>
      <button type="button" className={`btn ${tone} small`} onClick={() => dialog.current?.showModal()}>{children}</button>
      <dialog ref={dialog} className="dialog" aria-label={title} onClose={onClose}>
        <div className="stack">
          <h3>{title}</h3>
          <p>{text}</p>
          {error && <p className="alert" role="alert">{error}</p>}
          <div className="buttons">
            <button key={error ? "close" : "cancel"} type="button" autoFocus className="btn secondary" disabled={busy} onClick={() => dialog.current?.close()}>{error ? "Close" : "Cancel"}</button>
            {!error && (submit ?? <button className={`btn ${tone}`}>{action}</button>)}
          </div>
        </div>
      </dialog>
    </>
  );
}
