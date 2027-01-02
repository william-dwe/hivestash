"use client";

import { unstable_rethrow, useRouter } from "next/navigation";
import { useRef, useState, useTransition } from "react";
import { moveItem } from "@/actions";
import AssetPicker from "@/app/component/ui/asset-picker";
import { useFeedback } from "@/app/component/ui/feedback";
import Popup from "@/app/component/ui/popup";
import type { Movable } from "@/lib";

const words = { wiki: "page", note: "note", raw: "note", skill: "skill" };

// Moves what the page shows to another asset. An item has exactly one.
export default function ChangeAsset({ item, asset }: { item: Movable; asset?: string }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  return (
    <>
      <button type="button" className="btn secondary small" onClick={() => setOpen(true)}>Change asset</button>
      {open && (
        <Popup label="Change asset" busy={busy} onClose={() => setOpen(false)}>
          <MoveForm item={item} asset={asset} onBusy={setBusy} onClose={() => setOpen(false)} />
        </Popup>
      )}
    </>
  );
}

function MoveForm({ item, asset, onBusy, onClose }: { item: Movable; asset?: string; onBusy: (busy: boolean) => void; onClose: () => void }) {
  const router = useRouter();
  const feedback = useFeedback();
  const [chosen, setChosen] = useState<string[]>([]);
  const [problem, setProblem] = useState(item.blocked ? item.reason ?? "" : "");
  const [busy, start] = useTransition();
  const sending = useRef(false); // busy is a moment late for a double click
  const target = item.assets.find((a) => a.name === chosen[0]);

  function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current || !target) return;
    sending.current = true;
    onBusy(true);
    start(async () => {
      try {
        const outcome = await moveItem(target.name, { kind: item.kind, path: item.path, version: item.version });
        if (outcome.ok) {
          feedback.show({ title: `Moved to ${target.name}`, detail: "Agents that hold it can find it now", good: true });
          onClose();
        } else {
          setProblem(outcome.problem);
          if (outcome.stale) router.refresh();
        }
      } catch (e) {
        unstable_rethrow(e); // a redirect to sign-in must still happen
        setProblem("It is not known whether it was moved. Close this and look at its asset before trying again.");
        router.refresh();
      } finally {
        sending.current = false;
        onBusy(false);
      }
    });
  }

  return (
    <form className="stack access move" onSubmit={save} aria-busy={busy}>
      <div>
        <h3>Change asset</h3>
        <p className="muted">{asset ? `It belongs to ${asset} now.` : "It has no asset yet, so only you see it."}</p>
      </div>
      {problem && <p className="alert" role="alert">{problem}</p>}
      {!item.blocked && (
        <fieldset>
          <legend>Move to</legend>
          {item.assets.length > 0
            ? <AssetPicker single autoFocus assets={item.assets.map((a) => a.name)} chosen={chosen} onChange={(c) => { setChosen(c); setProblem(""); }} />
            : <p className="muted">The config of your hivestash-db lists no other asset.</p>}
        </fieldset>
      )}
      {/* Always there, so that screen readers announce what appears in it. */}
      <div role="status">{target?.wider && <p className="alert warn">Every agent with {target.name} will see this {words[item.kind]}.</p>}</div>
      <div className="buttons">
        <button type="button" className="btn secondary" disabled={busy} onClick={onClose}>Cancel</button>
        <button className="btn primary" disabled={busy || !target}>Move</button>
      </div>
    </form>
  );
}
