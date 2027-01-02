"use client";

// A box to search the assets in and choose several, or a single one. The consent page has the same one without
// React: server/internal/handler/oauth/consent.js.
import { useId, useRef, useState } from "react";
import { matching, move, only, toggled } from "./asset";

export default function AssetPicker({ assets, chosen, onChange, single = false, autoFocus }: {
  assets: string[]; chosen: string[]; onChange: (chosen: string[]) => void; single?: boolean; autoFocus?: boolean;
}) {
  const id = useId();
  const search = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState("");
  const [open, setOpen] = useState(false);
  const [active, setActive] = useState(-1);
  const shown = matching(assets, typed);
  const option = (i: number) => `${id}-${i}`;

  function toggle(asset: string) {
    onChange((single ? only : toggled)(chosen, asset));
    setTyped("");
    if (single) close(); else setActive(assets.indexOf(asset));
  }
  function goTo(i: number) {
    setOpen(true);
    setActive(i);
    document.getElementById(option(i))?.scrollIntoView({ block: "nearest" });
  }
  function close() {
    setOpen(false);
    setActive(-1);
  }

  return (
    <div className="combo">
      <div className="combo-field">
        {assets.filter((a) => chosen.includes(a)).map((a) => (
          <span className="chip" key={a}>
            {a}
            <button type="button" aria-label={`Remove ${a}`} onClick={() => { onChange(toggled(chosen, a)); search.current?.focus(); }}>×</button>
          </span>
        ))}
        <input ref={search} type="text" role="combobox" aria-label="Search assets" autoFocus={autoFocus} aria-autocomplete="list" aria-controls={id}
          aria-expanded={open && shown.length > 0} aria-activedescendant={open && active >= 0 ? option(active) : undefined}
          placeholder="Search assets" autoComplete="off" autoCapitalize="none" spellCheck={false} value={typed}
          onChange={(e) => { setTyped(e.target.value); setOpen(true); setActive(e.target.value.trim() && matching(assets, e.target.value).length ? 0 : -1); }}
          onClick={() => setOpen(true)}
          onBlur={close}
          onKeyDown={(e) => {
            if (e.nativeEvent.isComposing) return;
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              goTo(move(active, e.key === "ArrowDown" ? 1 : -1, shown.length, open));
            } else if (e.key === "Enter") {
              e.preventDefault(); // never sends the form from here
              if (open && shown[active]) toggle(shown[active]);
            } else if (e.key === "Escape" && open) {
              e.preventDefault(); // closes the list and not the popup around it
              close();
            }
          }} />
      </div>
      {/* Pressing the mouse here leaves the focus in the box. */}
      <ul id={id} role="listbox" aria-label="Assets" aria-multiselectable={!single} hidden={!open || shown.length === 0} className="combo-list" onMouseDown={(e) => e.preventDefault()}>
        {shown.map((a, i) => (
          <li key={a} id={option(i)} role="option" aria-selected={chosen.includes(a)} className={i === active ? "active" : undefined} onClick={() => toggle(a)}>{a}</li>
        ))}
      </ul>
      {open && shown.length === 0 && <p className="combo-list muted">No match</p>}
    </div>
  );
}
