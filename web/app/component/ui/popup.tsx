"use client";

import { useLayoutEffect, useRef } from "react";

// A popup that is open for as long as it is rendered. Escape, a click outside and onClose's own buttons close it.
export default function Popup({ label, onClose, children }: { label: string; onClose: () => void; children: React.ReactNode }) {
  const dialog = useRef<HTMLDialogElement>(null);
  const outside = useRef(false); // whether the press began on the backdrop, so that selecting text never closes it
  // A layout effect, because its clean-up still finds the dialog on the page: only then does closing it
  // give the focus back to the button that opened it.
  useLayoutEffect(() => {
    const d = dialog.current!;
    d.showModal();
    return () => d.close();
  }, []);
  return (
    <dialog ref={dialog} className="dialog popup" aria-label={label} onClose={onClose}
      onMouseDown={(e) => {
        const b = e.currentTarget.getBoundingClientRect();
        outside.current = e.clientX < b.left || e.clientX > b.right || e.clientY < b.top || e.clientY > b.bottom;
      }}
      onClick={(e) => { if (outside.current && e.target === e.currentTarget) e.currentTarget.close(); }}>
      {children}
    </dialog>
  );
}
