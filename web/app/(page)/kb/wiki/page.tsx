import Link from "next/link";
import Badges from "@/app/component/ui/badges";
import Documents from "@/app/component/knowledge/documents";
import { listDocuments } from "@/lib";

type Query = { q?: string; type?: string; review?: string };

export default async function Wiki({ searchParams }: { searchParams: Promise<Query> }) {
  const { q = "", type = "", review = "" } = await searchParams;
  const found = await listDocuments("wiki", q);
  const types = [...new Set(found.map((p) => p.type))].filter(Boolean).sort();
  const pages = found.filter((p) => (!type || p.type === type) && (!review || (p.verification === "verified" ? "verified" : "unverified") === review));
  const href = (change: Query) =>
    `/kb/wiki?${new URLSearchParams(Object.entries({ q, type, review, ...change }).filter(([, v]) => v))}`;
  return (
    <Documents path="/kb/wiki" title="Wiki" about="Pages your agents read, and which of them you have verified" icon="pages"
      pages={pages} q={q} empty="No pages here."
      columns={[
        { label: "Type", value: (p) => p.type },
        { label: "Domain", value: (p) => p.domain },
        {
          label: "Review",
          value: (p) => <span className={p.verification === "verified" ? "badge good" : "badge"}>{p.verification || "unverified"}</span>,
        },
        { label: "", value: (p) => <Badges page={p} /> },
      ]}
      filters={
        <div className="toolbar">
          <div className="segmented">
            {["", "unverified", "verified"].map((r) => (
              <Link key={r} href={href({ review: r })} aria-current={r === review}>{r || "all"}</Link>
            ))}
          </div>
          <div className="chips">
            {["", ...types].map((t) => (
              <Link key={t} href={href({ type: t })} className="chip" aria-current={t === type}>{t || "every type"}</Link>
            ))}
          </div>
        </div>
      } />
  );
}
