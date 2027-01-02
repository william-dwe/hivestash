"use client";

import Link from "next/link";
import { unstable_rethrow, useRouter } from "next/navigation";
import { useRef, useState, useTransition } from "react";
import { assign } from "@/actions";
import { useFeedback } from "@/app/component/ui/feedback";
import Select from "@/app/component/ui/select";
import type { Unassigned } from "@/lib";
import { assigned, keyOf, kinds } from "./assign";

// Everything without an asset, to tick and give one.
export default function Unsorted({ items, assets }: { items: Unassigned[]; assets: string[] }) {
  const router = useRouter();
  const feedback = useFeedback();
  const [ticked, setTicked] = useState<Set<string>>(new Set());
  const [asset, setAsset] = useState("");
  const [problem, setProblem] = useState("");
  const [busy, start] = useTransition();
  const sending = useRef(false); // busy is a moment late for a double click
  const heading = useRef<HTMLHeadingElement>(null);
  const free = items.filter((i) => !i.blocked);
  const chosen = free.filter((i) => ticked.has(keyOf(i))); // what has gone meanwhile does not count
  const all = free.length > 0 && chosen.length === free.length;

  function tick(i: Unassigned, on: boolean) {
    const next = new Set(ticked);
    if (on) next.add(keyOf(i)); else next.delete(keyOf(i));
    setTicked(next);
  }

  function save(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (sending.current || !asset || chosen.length === 0) return;
    sending.current = true;
    start(async () => {
      try {
        const outcome = await assign(asset, chosen.map(({ kind, path, version }) => ({ kind, path, version })));
        if (outcome.ok) {
          setProblem("");
          setTicked(new Set());
          feedback.show({ title: assigned(chosen.length, asset), detail: "Agents that hold it can find them now", good: true });
          heading.current?.focus(); // the button is off again
        } else {
          setProblem(outcome.problem);
          if (outcome.stale) router.refresh();
        }
      } catch (e) {
        unstable_rethrow(e); // a redirect to sign-in must still happen
        setProblem("It is not known whether that was saved. Check the list before trying again.");
        router.refresh();
      } finally {
        sending.current = false;
      }
    });
  }

  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 ref={heading} tabIndex={-1}>No asset yet <span className="count">{items.length}</span></h2>
          <p className="muted">Until they have one, only you can see these.</p>
        </div>
      </div>
      {problem && <p className="alert" role="alert">{problem}</p>}
      {items.length > 0 && assets.length === 0 && (
        <p className="alert warn">The config of your hivestash-db lists no assets. Add them there first, for example &quot;assets&quot;: [&quot;general&quot;].</p>
      )}
      {items.length === 0 ? <p className="empty">Everything has an asset.</p> : (
        <form onSubmit={save} aria-busy={busy}>
          <div className="assign-bar">
            <label className="check">
              <input type="checkbox" checked={all} disabled={free.length === 0} ref={(el) => { if (el) el.indeterminate = chosen.length > 0 && !all; }}
                onChange={() => setTicked(all ? new Set() : new Set(free.map(keyOf)))} />
              <span>Select all</span>
            </label>
            <strong className="grow" role="status">{chosen.length} selected</strong>
            <Select aria-label="Asset" value={asset} onChange={(e) => setAsset(e.target.value)}>
              <option value="">Choose an asset</option>
              {assets.map((a) => <option key={a} value={a}>{a}</option>)}
            </Select>
            <button className="btn primary" disabled={busy || !asset || chosen.length === 0}>Assign</button>
          </div>
          <ul className="unsorted">
            {items.map((i) => (
              <li key={i.path}>
                <label>
                  <input type="checkbox" disabled={i.blocked} checked={ticked.has(keyOf(i)) && !i.blocked} onChange={(e) => tick(i, e.target.checked)} />
                  <span>
                    <strong>{i.title || i.path}</strong>
                    <small>{kinds[i.kind]}{i.reason && <> · {i.reason}</>}</small>
                  </span>
                </label>
                {i.sensitive && <span className="badge warn">sensitive</span>}
                <Link href={`/document?id=${encodeURIComponent(i.id)}`} aria-label={`Open ${i.title || i.path}`}>Open</Link>
              </li>
            ))}
          </ul>
        </form>
      )}
    </section>
  );
}
