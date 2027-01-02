"use client";

import { useRouter } from "next/navigation";
import Popup from "@/app/component/ui/popup";

// The popup of a review. It is open while the address says so.
export function ReviewPopup({ label, children }: { label: string; children: React.ReactNode }) {
  const router = useRouter();
  return (
    <Popup label={label} className="popup review" onClose={() => router.replace("/kb/skills", { scroll: false })}>
      {children}
    </Popup>
  );
}

// Closes the popup around it.
export function Cancel() {
  return <button type="button" className="btn secondary" onClick={(e) => e.currentTarget.closest("dialog")?.close()}>Cancel</button>;
}
