import Link from "next/link";
import { api, type Page } from "../../lib";
import Frame from "../frame";
import { Documents, state } from "./documents";

export default async function Wiki({ searchParams }: { searchParams: Promise<{ q?: string; type?: string }> }) {
  const { q = "", type = "" } = await searchParams;
  const found = (await api<Page[]>(`/pages?q=${encodeURIComponent(q)}`)) ?? [];
  // A search covers inbox notes too; browsing shows the wiki only.
  const wiki = q ? found : found.filter((p) => !p.inbox);
  const types = [...new Set(wiki.map((p) => p.type))].filter(Boolean).sort();
  const pages = type ? wiki.filter((p) => p.type === type) : wiki;
  const href = (t: string) => `/kb?${new URLSearchParams({ ...(q && { q }), ...(t && { type: t }) })}`;
  return (
    <Frame icon="book" title="Knowledge Base" about="Wiki pages your agents read">
      <div className="chips">
        {["", ...types].map((t) => (
          <Link key={t} href={href(t)} className="chip" aria-current={t === type}>{t || "all"}</Link>
        ))}
      </div>
      <Documents heading={q ? "Results" : "Wiki"} icon="book" pages={pages} empty="Nothing to show."
        columns={[
          { label: "Type", value: (p) => p.type },
          { label: "Domain", value: (p) => p.domain },
          { label: "Verification", value: (p) => p.verification },
          state,
        ]}
        form={
          <form className="inline-form" action="/kb">
            <input name="q" defaultValue={q} placeholder="Search wiki and inbox" aria-label="Search wiki and inbox" />
            <button className="btn primary">Search</button>
          </form>
        } />
    </Frame>
  );
}
