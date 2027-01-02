"use client";

import { useRouter } from "next/navigation";
import Popup from "@/app/component/ui/popup";
import { useBusy } from "./decide";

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
  return <button type="button" className="btn secondary" disabled={useBusy()} onClick={(e) => e.currentTarget.closest("dialog")?.close()}>{label}</button>;
}
