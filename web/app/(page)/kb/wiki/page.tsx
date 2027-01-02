import Badges, { AssetBadge } from "@/app/component/ui/badges";
import Documents from "@/app/component/knowledge/documents";
import { everyOption, filtered, name, read } from "@/app/component/knowledge/filters";
import { listDocuments } from "@/lib";

export default async function Wiki({ searchParams }: { searchParams: Promise<Partial<Record<string, string | string[]>>> }) {
  const query = await searchParams;
  const q = [query.q ?? ""].flat()[0];
  const selection = read(query);
  const found = await listDocuments("wiki", q);
  return (
    <Documents path="/kb/wiki" title="Wiki" heading="Search your wiki" noun="Pages" icon="pages"
      pages={filtered(found, selection)} q={q} empty="No pages here."
      filters={{ path: "/kb/wiki", q, total: found.length, selection, options: everyOption(found, selection) }}
      columns={[
        { label: "Type", filter: "type", value: (p) => p.type && name("type", p.type) },
        { label: "Domain", filter: "domain", value: (p) => p.domain },
        { label: "Asset", filter: "asset", value: (p) => <AssetBadge asset={p.asset} /> },
        {
          label: "Review", filter: "review",
          value: (p) => <span className={p.verification === "verified" ? "badge good" : "badge"}>{p.verification || "unverified"}</span>,
        },
        { label: "", value: (p) => <Badges page={p} /> },
      ]} />
  );
}
