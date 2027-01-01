"use client";

import { useActionState, useState } from "react";
import { createKey, type Made } from "@/actions";
import Icon from "@/app/component/ui/icons";
import { Permission } from "./permission";
import { SetupPopup } from "./setup";

export default function CreateKey({ url }: { url: string }) {
  const [made, create, busy] = useActionState<Made, FormData>(createKey, {});
  const [seen, setSeen] = useState("");
  return (
    <>
      <form action={create} className="inline-form end">
        <input name="name" placeholder="new-key-name" aria-label="New key name" maxLength={60} required />
        <Permission label="Permission of the new key" value="capture" />
        <button className="btn primary" disabled={busy}><Icon name="plus" />Create key</button>
      </form>
      {made.error && <p className="alert" role="alert">{made.error}</p>}
      {made.key && made.key !== seen && <SetupPopup key={made.key} name={made.name ?? ""} value={made.key} url={url} onClose={() => setSeen(made.key!)} />}
    </>
  );
}
