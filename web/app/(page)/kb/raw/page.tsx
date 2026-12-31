import Badges from "@/app/component/ui/badges";
import Documents from "@/app/component/knowledge/documents";
import { listDocuments } from "@/lib";

export default async function Raw({ searchParams }: { searchParams: Promise<{ q?: string }> }) {
  const { q = "" } = await searchParams;
  return (
    <Documents path="/kb/raw" title="Raw" about="Originals as they were saved. Nothing edits them." icon="inbox"
      pages={await listDocuments("raw", q)} q={q} empty="Nothing has been saved yet."
      columns={[
        { label: "Saved by", value: (p) => p.author },
        { label: "Date", value: (p) => p.date },
        { label: "", value: (p) => <Badges page={p} /> },
      ]} />
  );
}
