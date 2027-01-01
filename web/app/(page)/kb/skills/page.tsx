import Documents from "@/app/component/knowledge/documents";
import { listDocuments } from "@/lib";

export default async function Skills({ searchParams }: { searchParams: Promise<{ q?: string }> }) {
  const { q = "" } = await searchParams;
  return (
    <Documents path="/kb/skills" title="Skills" heading="Search your skills" noun="Skills" icon="skill"
      pages={await listDocuments("skill", q)} q={q} empty="No skills yet. Each one is a folder in skills/ with a SKILL.md." />
  );
}
