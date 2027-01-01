"use client";

import Icon from "./component/ui/icons";

// Shown instead of any page that fails. "unreachable" is UNREACHABLE in lib.ts, which only the server can import.
export default function Failed({ error }: { error: Error & { digest?: string } }) {
  const down = error.digest === "unreachable";
  return (
    <div className="signin">
      <div className="signin-box stack">
        <div className="signin-title">
          <span className="logo"><Icon name="hive" /></span>
          <h1>{down ? "Cannot reach Hivestash" : "Something went wrong"}</h1>
          <p className="muted">{down ? "Its server is not answering. It may be restarting." : "This page could not be shown."}</p>
          <button type="button" className="btn primary" onClick={() => location.reload()}>Try again</button>
        </div>
      </div>
    </div>
  );
}
