import Link from "next/link";
import { api, type Page } from "../lib";
import Badges from "./badges";

export default async function Pages({ searchParams }: { searchParams: Promise<{ q?: string }> }) {
  const q = (await searchParams).q ?? "";
  const pages = (await api<Page[]>(`/pages?q=${encodeURIComponent(q)}`)) ?? [];
  return (
    <>
      <form className="row" action="/">
        <input name="q" defaultValue={q} placeholder="Search pages and notes" />
        <button>Search</button>
      </form>
      <p className="meta">{pages.length} {q ? "matches" : "pages and notes"}</p>
      <ul className="list">
        {pages.map((p) => (
          <li key={p.path}>
            <Link href={`/page?id=${encodeURIComponent(p.id)}`}>{p.title || p.id}</Link>
            <Badges page={p} />
            <div className="meta">{p.inbox ? "inbox note" : `${p.type} · ${p.domain} · ${p.verification}`}</div>
            {p.snippet && <div>{p.snippet}</div>}
          </li>
        ))}
      </ul>
    </>
  );
}
