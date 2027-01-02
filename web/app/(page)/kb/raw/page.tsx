import Badges, { AssetBadge } from "@/app/component/ui/badges";
import Documents from "@/app/component/knowledge/documents";
import { everyOption, filtered, read, type Key } from "@/app/component/knowledge/filters";
import { listDocuments } from "@/lib";

const keys: Key[] = ["asset"];

export default async function Raw({ searchParams }: { searchParams: Promise<Partial<Record<string, string | string[]>>> }) {
  const query = await searchParams;
  const q = [query.q ?? ""].flat()[0];
  const selection = read(query, keys);
  const found = await listDocuments("raw", q);
  return (
    <Documents path="/kb/raw" title="Raw" heading="Search your raw notes" noun="Notes" icon="inbox"
      pages={filtered(found, selection)} q={q} empty="Nothing has been saved yet."
      filters={{ path: "/kb/raw", q, total: found.length, selection, options: everyOption(found, selection, keys) }}
      columns={[
        { label: "Saved by", value: (p) => p.author },
        { label: "Date", value: (p) => p.date },
        { label: "Asset", filter: "asset", value: (p) => <AssetBadge asset={p.asset} /> },
        { label: "", value: (p) => <Badges page={p} /> },
      ]} />
  );
}
