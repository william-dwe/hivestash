import Frame from "@/app/component/layout/frame";

export default function NotFound() {
  return (
    <Frame icon="pages" title="Not found" about="Nothing has this address">
      <section className="card"><p className="empty">This document does not exist, or no longer does.</p></section>
    </Frame>
  );
}
