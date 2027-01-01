"use client";

import { useEffect, useState } from "react";
import Icon from "../ui/icons";

// A document's id, with a button that copies the id alone.
export default function DocId({ id }: { id: string }) {
  const [done, setDone] = useState(false);
  useEffect(() => {
    if (!done) return;
    const t = setTimeout(() => setDone(false), 2000);
    return () => clearTimeout(t);
  }, [done]);
  return (
    <div className="id">
      <code>{id}</code>
      <button type="button" className="btn ghost icon" aria-label={`Copy ID ${id}`} title={done ? "Copied" : "Copy ID"}
        onClick={() => navigator.clipboard.writeText(id).then(() => setDone(true))}>
        <Icon name={done ? "check" : "copy"} />
      </button>
      <span className="sr-only" role="status">{done ? "ID copied" : ""}</span>
    </div>
  );
}
