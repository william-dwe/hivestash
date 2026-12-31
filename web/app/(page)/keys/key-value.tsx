"use client";

import { useState } from "react";
import Icon from "@/app/component/ui/icons";

// A key in a row: masked until asked for, as in Hivellama.
export default function KeyValue({ name, value }: { name: string; value: string }) {
  const [shown, setShown] = useState(false);
  const [done, setDone] = useState(false);
  return (
    <div className="keybox">
      <code>{shown ? value : `${value.slice(0, 8)}${"•".repeat(12)}${value.slice(-4)}`}</code>
      <button type="button" className="btn ghost icon" aria-label={`${shown ? "Hide" : "Show"} the key of ${name}`}
        title={shown ? "Hide" : "Show"} onClick={() => setShown(!shown)}>
        <Icon name="eye" />
      </button>
      <button type="button" className="btn ghost icon" aria-label={`Copy the key of ${name}`} title={done ? "Copied" : "Copy"}
        onClick={() => navigator.clipboard.writeText(value).then(() => setDone(true), () => setShown(true))}>
        <Icon name={done ? "check" : "copy"} />
      </button>
    </div>
  );
}
