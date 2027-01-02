"use client";

import { useEffect, useLayoutEffect, useRef, type RefObject } from "react";

// Keeps a dialog open against Escape and the back gesture while something is under way in it.
export function useHold(dialog: RefObject<HTMLDialogElement | null>, busy: boolean) {
  useEffect(() => {
    if (!busy) return;
    const d = dialog.current!;
    const stop = (e: Event) => { if (e.type === "cancel" || (e as KeyboardEvent).key === "Escape") e.preventDefault(); };
    // The window, because the focus leaves the dialog when the button that has it is locked.
    addEventListener("keydown", stop, true);
    d.addEventListener("cancel", stop);
    d.setAttribute("closedby", "none");
    return () => {
      removeEventListener("keydown", stop, true);
      d.removeEventListener("cancel", stop);
      d.removeAttribute("closedby");
    };
  }, [dialog, busy]);
}

// A popup that is open for as long as it is rendered. Escape, a click outside and onClose's own buttons close it.
// With an anchor, style.css can place it under that spot through --x and --y.
export default function Popup({ label, onClose, children, className = "popup", anchor, busy = false }: {
  label: string; onClose: () => void; children: React.ReactNode; className?: string; anchor?: DOMRect; busy?: boolean;
}) {
  const dialog = useRef<HTMLDialogElement>(null);
  const outside = useRef(false); // whether the press began on the backdrop, so that selecting text never closes it
  // A layout effect, because its clean-up still finds the dialog on the page: only then does closing it
  // give the focus back to the button that opened it.
  useLayoutEffect(() => {
    const d = dialog.current!;
    d.showModal();
    if (anchor) {
      d.style.setProperty("--x", `${Math.max(8, Math.min(anchor.right + 8 - d.offsetWidth, innerWidth - d.offsetWidth - 8))}px`);
      d.style.setProperty("--y", `${Math.max(8, Math.min(anchor.bottom + 8, innerHeight - d.offsetHeight - 8))}px`);
    }
    return () => d.close();
  }, [anchor]);
  useHold(dialog, busy);
  return (
    <dialog ref={dialog} className={`dialog ${className}`} aria-label={label} // A popup opened from within this one closes on its own.
      onClose={(e) => { if (e.target === e.currentTarget) onClose(); }}
      onMouseDown={(e) => {
        const b = e.currentTarget.getBoundingClientRect();
        outside.current = e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom;
      }}
      onClick={(e) => { if (!busy && outside.current && e.target === e.currentTarget) e.currentTarget.close(); }}>
      {children}
    </dialog>
  );
}
