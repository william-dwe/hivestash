"use client";

import { useRouter } from "next/navigation";
import { createContext, useContext, useEffect, useRef, useState } from "react";
import Icon from "../ui/icons";
import Popup from "../ui/popup";
import { allState, columns, describe, href, selected, type Key, type Options, type Selection } from "./filters";

export type FilterState = { path: string; q: string; total: number; selection: Selection; options: Options };
type Open = { keys: Key[]; anchor: DOMRect; all: boolean };
type Context = FilterState & { open?: Open; show: (keys: Key[], button: HTMLElement) => void; remove: (key: Key) => void };

const Filters = createContext<Context | null>(null);

// Holds the one popup that the column headers and the phone's Filter button open.
export function FilterProvider({ state, children }: { state: FilterState; children: React.ReactNode }) {
  const router = useRouter();
  const [open, setOpen] = useState<Open>();
  const opener = useRef<HTMLElement>(null);
  const url = href(state.path, state.q, state.selection);
  useEffect(() => setOpen(undefined), [url]); // Back, say, while it is open
  const go = (selection: Selection) => router.push(href(state.path, state.q, selection), { scroll: false });
  const close = () => {
    setOpen(undefined);
    opener.current?.focus(); // not every browser gives it back by itself
  };
  return (
    <Filters.Provider value={{
      ...state, open,
      show: (keys, button) => {
        opener.current = button;
        setOpen({ keys, anchor: button.getBoundingClientRect(), all: button.dataset.filter === "all" });
      },
      remove: (key) => {
        // The label goes away with its filter, so the focus moves to the button for that column.
        const button = [key, "all"].map((k) => document.querySelector<HTMLElement>(`[data-filter="${k}"]`)).find((b) => b?.offsetParent);
        button?.focus();
        go({ ...state.selection, [key]: [] });
      },
    }}>
      {children}
      {open && (
        <Popup className="filter-pop" anchor={open.anchor} onClose={close}
          label={open.keys.length > 1 ? "Filter pages" : `Filter by ${open.keys[0]}`}>
          <Choices keys={open.keys} state={state} apply={(next) => { close(); if (next) go(next); }} />
        </Popup>
      )}
    </Filters.Provider>
  );
}

// The checkboxes. Nothing changes until Apply; closing the popup throws the ticks away.
function Choices({ keys, state, apply }: { keys: Key[]; state: FilterState; apply: (next?: Selection) => void }) {
  const values = (key: Key) => (state.options[key] ?? []).map((o) => o.value);
  const start = (key: Key) => new Set(state.selection[key].length ? state.selection[key] : values(key));
  const [ticked, setTicked] = useState(() => Object.fromEntries(keys.map((k) => [k, start(k)])) as Record<Key, Set<string>>);
  const set = (key: Key, next: Set<string>) => setTicked({ ...ticked, [key]: next });
  const nothing = keys.some((k) => values(k).length > 0 && allState(values(k), ticked[k]) === "none");
  const many = keys.length > 1;
  return (
    <form onSubmit={(e) => {
      e.preventDefault();
      if (nothing) return;
      // A column left as it was keeps its filter, also when the search shows only some of its values.
      const changed = keys.filter((k) => values(k).some((v) => ticked[k].has(v) !== start(k).has(v)));
      apply(changed.length ? { ...state.selection, ...Object.fromEntries(changed.map((k) => [k, selected(values(k), ticked[k])])) } : undefined);
    }}>
      {many && <h3>Filter pages</h3>}
      {columns.filter((c) => keys.includes(c.key)).map(({ key, label }) => {
        const all = allState(values(key), ticked[key]);
        return (
          <fieldset key={key}>
            <legend>{many ? label : `Filter by ${label.toLowerCase()}`}</legend>
            <label className="check all">
              <input type="checkbox" checked={all === "all"} ref={(el) => { if (el) el.indeterminate = all === "some"; }}
                onChange={() => set(key, new Set(all === "all" ? [] : values(key)))} />
              <span>All</span><span className="n">{state.total}</span>
            </label>
            <div className="values">
              {(state.options[key] ?? []).map((o) => (
                <label className="check" key={o.value}>
                  <input type="checkbox" checked={ticked[key].has(o.value)} onChange={(e) => {
                    const next = new Set(ticked[key]);
                    if (e.target.checked) next.add(o.value); else next.delete(o.value);
                    set(key, next);
                  }} />
                  <span>{o.label}</span><span className="n">{o.count}</span>
                </label>
              ))}
            </div>
          </fieldset>
        );
      })}
      <div className="buttons">
        <button type="button" className="btn secondary small" onClick={(e) => e.currentTarget.closest("dialog")!.close()}>Cancel</button>
        <button className="btn primary small" disabled={nothing}>Apply</button>
      </div>
    </form>
  );
}

const useFilters = () => useContext(Filters)!;

export function ColumnButton({ column, label }: { column: Key; label: string }) {
  const { selection, open, show } = useFilters();
  const on = selection[column].length > 0;
  return (
    <button type="button" className={on ? "th on" : "th"} data-filter={column} aria-haspopup="dialog"
      aria-expanded={open?.all === false && open.keys[0] === column}
      aria-label={`Filter by ${label.toLowerCase()}${on ? ", in use" : ""}`}
      onClick={(e) => show([column], e.currentTarget)}>
      {label}<Icon name="filter" />
    </button>
  );
}

// A label for each filter in use, and on a phone, which has no column headers, the button for all of them.
export function Applied() {
  const { selection, options, open, show, remove } = useFilters();
  return (
    <div className="applied">
      {columns.filter(({ key }) => selection[key].length > 0).map(({ key }) => (
        <button type="button" className="tag" key={key} onClick={() => remove(key)}
          aria-label={`Remove filter ${describe(key, selection[key])}`}>
          {describe(key, selection[key])}<Icon name="close" />
        </button>
      ))}
      {columns.some(({ key }) => options[key]?.length) && (
        <button type="button" className="btn secondary small only-phone" data-filter="all" aria-haspopup="dialog"
          aria-expanded={open?.all ?? false} onClick={(e) => show(columns.map((c) => c.key).filter((key) => options[key]), e.currentTarget)}>
          <Icon name="filter" />Filter
        </button>
      )}
    </div>
  );
}
