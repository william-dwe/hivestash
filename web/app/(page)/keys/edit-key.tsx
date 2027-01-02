"use client";

import { unstable_rethrow } from "next/navigation";
import { useRef, useState, useTransition } from "react";
import { setAccess } from "@/actions";
import Icon from "@/app/component/ui/icons";
import Popup from "@/app/component/ui/popup";
import AccessFields, { type Access } from "./access-fields";
import { general } from "./asset-names";

function EditForm({ client, name, assets, value, onClose }: { client: string; name: string; assets: string[]; value: Access; onClose: () => void }) {
  // A key from before there were assets starts like a new one.
  const held = value.assets.filter((a) => assets.includes(a));
  const [access, setLocal] = useState<Access>({ ...value, assets: held.length ? held : assets.filter((a) => a === general) });
  const [error, setError] = useState("");
  const [busy, start] = useTransition();
  const sending = useRef(false);

  function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current) return;
    if (access.roles.length === 0) return setError("Choose at least one role.");
    sending.current = true;
    start(async () => {
      try {
        const { error } = await setAccess(client, access);
        if (error) setError(error);
        else onClose();
      } catch (e) {
        unstable_rethrow(e); // a redirect to sign-in must still happen
        setError("Cannot reach Hivestash. Try again in a moment.");
      } finally {
        sending.current = false;
      }
    });
  }

  return (
    <form className="stack" onSubmit={save}>
      <div>
        <h3>Edit {name}</h3>
        <p className="muted">It applies from the key's next request.</p>
      </div>
      {error && <p className="alert" role="alert">{error}</p>}
      <AccessFields assets={assets} value={access} onChange={setLocal} />
      <hr />
      <div className="buttons">
        <button type="button" className="btn secondary" onClick={onClose}>Cancel</button>
        <button className="btn primary" disabled={busy}>Save</button>
      </div>
    </form>
  );
}

export default function EditKey(props: { client: string; name: string; assets: string[]; value: Access }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="btn secondary small" aria-label={`Edit ${props.name}`} onClick={() => setOpen(true)}><Icon name="edit" />Edit</button>
      {open && <Popup label={`Edit ${props.name}`} onClose={() => setOpen(false)}><EditForm {...props} onClose={() => setOpen(false)} /></Popup>}
    </>
  );
}
