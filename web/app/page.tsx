import Link from "next/link";
import { api, type Page } from "../lib";
import Badges from "./badges";
import Icon from "./icons";

export default async function Pages({ searchParams }: { searchParams: Promise<{ q?: string; type?: string }> }) {
  const { q = "", type = "" } = await searchParams;
  const found = (await api<Page[]>(`/pages?q=${encodeURIComponent(q)}`)) ?? [];
  const kind = (p: Page) => (p.inbox ? "inbox" : p.type);
  const kinds = [...new Set(found.map(kind))].filter(Boolean).sort();
  const pages = type ? found.filter((p) => kind(p) === type) : found;
  const href = (t: string) => `/?${new URLSearchParams({ ...(q && { q }), ...(t && { type: t }) })}`;
  return (
    <>
      <div className="heading">
        <h1>Pages</h1>
        <p>Everything your agents have saved.</p>
      </div>
      {!q && (
        <div className="stats">
          <div className="card"><b>{found.filter((p) => !p.inbox).length}</b><span>Wiki pages</span></div>
          <div className="card"><b>{found.filter((p) => p.inbox).length}</b><span>Unprocessed notes</span></div>
          <div className="card"><b>{found.filter((p) => p.sensitive).length}</b><span>Sensitive</span></div>
        </div>
      )}
      <form className="row" action="/">
        <input name="q" defaultValue={q} placeholder="Search pages and notes" aria-label="Search pages and notes" />
        <button className="btn">Search</button>
      </form>
      <div className="chips">
        {["", ...kinds].map((t) => (
          <Link key={t} href={href(t)} className="chip" aria-current={t === type}>{t || "all"}</Link>
        ))}
      </div>
      <p className="meta">{pages.length} {q ? "matches" : "shown"}</p>
      <div className="card" style={{ padding: 0 }}>
        {pages.length === 0 && <div className="empty">Nothing to show.</div>}
        <ul className="list">
          {pages.map((p) => (
            <li key={p.path}>
              <span className="icon"><Icon name={p.inbox ? "inbox" : "pages"} /></span>
              <div className="grow">
                <Link className="title" href={`/page?id=${encodeURIComponent(p.id)}`}>{p.title || p.id}</Link>
                <Badges page={p} />
                <div className="meta">{p.inbox ? "inbox note" : `${p.type} · ${p.domain} · ${p.verification}`}</div>
                {p.snippet && <div>{p.snippet}</div>}
              </div>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}
