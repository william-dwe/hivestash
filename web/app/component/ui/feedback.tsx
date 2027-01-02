"use client";

// The short message at the bottom of a page, and the row it is about. Both are outside the popups and
// rows that a decision takes away.
import { createContext, useContext, useEffect, useRef, useState } from "react";

type Message = { title: string; detail: string; good?: boolean; bad?: boolean };
const SHOWN_MS = 5000;

const Context = createContext({
  show: (_message: Message, _row?: string) => {}, clear: () => {}, lit: "", unlight: () => {},
});
export const useFeedback = () => useContext(Context);

export function Feedback({ children }: { children: React.ReactNode }) {
  const [message, setMessage] = useState<Message | null>(null);
  const [lit, setLit] = useState("");
  const lost = useRef(false); // the focus may be about to go with what is removed
  const [api] = useState(() => ({
    show: (next: Message, row = "") => { lost.current = true; setMessage(next); setLit(row); },
    clear: () => { lost.current = false; setMessage(null); setLit(""); },
    unlight: () => setLit(""),
  }));
  useEffect(() => {
    if (!message) return;
    const timer = setTimeout(() => setMessage(null), SHOWN_MS);
    return () => clearTimeout(timer);
  }, [message]);
  // New children are the page loaded anew. Move a focus that went with a removed button.
  useEffect(() => {
    if (!lost.current || document.activeElement !== document.body) return;
    lost.current = false;
    (document.querySelector<HTMLElement>("tr.fresh a") ?? document.getElementById("skills"))?.focus();
  }, [children]);
  return (
    <Context value={{ ...api, lit }}>
      {children}
      {/* Always there, so that screen readers announce what appears in it. */}
      <div className="toasts" role="status">
        {message && (
          <div className={message.bad ? "toast bad" : message.good ? "toast good" : "toast"}>
            <i aria-hidden="true">{message.bad ? "!" : "✓"}</i>
            <div>{message.title}<small>{message.detail}</small></div>
          </div>
        )}
      </div>
    </Context>
  );
}

// A table row that lights up for a moment when the message is about it.
export function Row({ name, children }: { name: string; children: React.ReactNode }) {
  const { lit, unlight } = useFeedback();
  return (
    <tr className={lit === name ? "fresh" : undefined} onAnimationEnd={(e) => { if (e.target === e.currentTarget) unlight(); }}>
      {children}
    </tr>
  );
}
