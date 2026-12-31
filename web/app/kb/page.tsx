import Link from "next/link";
import { api, type Page } from "../../lib";
import { Documents, Header } from "./documents";

export default async function Wiki({ searchParams }: { searchParams: Promise<{ q?: string; type?: string }> }) {
  const { q = "", type = "" } = await searchParams;
  const found = (await api<Page[]>(`/pages?q=${encodeURIComponent(q)}`)) ?? [];
  // A search covers inbox notes too; browsing shows the wiki only.
  const wiki = q ? found : found.filter((p) => !p.inbox);
  const types = [...new Set(wiki.map((p) => p.type))].filter(Boolean).sort();
  const pages = type ? wiki.filter((p) => p.type === type) : wiki;
  const href = (t: string) => `/kb?${new URLSearchParams({ ...(q && { q }), ...(t && { type: t }) })}`;
  return (
    <>
      <Header current="/kb" />
      <form className="row" action="/kb">
        <input name="q" defaultValue={q} placeholder="Search wiki and inbox" aria-label="Search wiki and inbox" />
        <button className="btn">Search</button>
      </form>
      <div className="chips">
        {["", ...types].map((t) => (
          <Link key={t} href={href(t)} className="chip" aria-current={t === type}>{t || "all"}</Link>
        ))}
      </div>
      <Documents pages={pages} icon="pages" empty="Nothing to show." />
    </>
  );
}
