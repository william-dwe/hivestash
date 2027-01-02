"use client";

import { useRouter } from "next/navigation";
import Popup from "@/app/component/ui/popup";
import { useBusy, useReturned } from "./decide";

// The popup of a review. It is open while the address says so.
export function ReviewPopup({ label, children }: { label: string; children: React.ReactNode }) {
  const router = useRouter();
  return (
    <Popup label={label} className="popup review" busy={useBusy()} onClose={() => router.replace("/kb/skills", { scroll: false })}>
      {children}
    </Popup>
  );
}

// In place of a review of what is no longer there.
export function Gone() {
  return (
    <ReviewPopup label="No longer waiting">
      <div className="stack">
        <p>That is no longer waiting.</p>
        <div className="buttons"><Cancel label="Close" /></div>
      </div>
    </ReviewPopup>
  );
}

// Closes the popup around it.
export function Cancel({ label = "Cancel" }: { label?: string }) {
  // autoFocus acts when the button appears anew, so Enter pressed again after Review again closes and decides nothing.
  return <button type="button" autoFocus={useReturned()} className="btn secondary" disabled={useBusy()} onClick={(e) => e.currentTarget.closest("dialog")?.close()}>{label}</button>;
}
