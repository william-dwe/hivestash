"use client";

import { useRef } from "react";

// A button that asks in a popup before its form is sent.
export default function Confirm({ title, text, action, tone = "danger", children }: {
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
