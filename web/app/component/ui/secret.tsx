"use client";

import { useState } from "react";
import Icon from "./icons";

// Text to copy, such as an address or a command.
export default function Secret({ value, what }: { value: string; what: string }) {
  const [done, setDone] = useState(false);
  return (
    <div className="secret">
      <pre>{value}</pre>
      <button type="button" className="btn ghost icon" aria-label={`${done ? "Copied" : "Copy"} ${what}`} title={done ? "Copied" : "Copy"}
        onClick={() => navigator.clipboard.writeText(value).then(() => setDone(true))}>
        <Icon name={done ? "check" : "copy"} />
      </button>
    </div>
  );
}
