"use client";

import { useLayoutEffect, useRef } from "react";

// A popup that is open for as long as it is rendered. Escape, a click outside and onClose's own buttons close it.
// With an anchor, style.css can place it under that spot through --x and --y.
export default function Popup({ label, onClose, children, className = "popup", anchor }: {
  label: string; onClose: () => void; children: React.ReactNode; className?: string; anchor?: DOMRect;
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
  return (
    <dialog ref={dialog} className={`dialog ${className}`} aria-label={label} // A popup opened from within this one closes on its own.
      onClose={(e) => { if (e.target === e.currentTarget) onClose(); }}
      onMouseDown={(e) => {
        const b = e.currentTarget.getBoundingClientRect();
        outside.current = e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom;
      }}
      onClick={(e) => { if (outside.current && e.target === e.currentTarget) e.currentTarget.close(); }}>
      {children}
    </dialog>
  );
}
