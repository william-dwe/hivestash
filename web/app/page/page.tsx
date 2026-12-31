import Link from "next/link";
import { notFound } from "next/navigation";
import { api, type Page } from "../../lib";
import Badges from "../badges";
import Frame from "../frame";
import Note from "./note";

// Settings at the top of a note, as "key: value" lines between --- marks.
function split(text: string): { fields: [string, string][]; body: string } {
  const m = /^---\n([\s\S]*?)\n---\n?/.exec(text);
  if (!m) return { fields: [], body: text };
  const fields = m[1].split("\n").flatMap((l): [string, string][] => {
    const at = l.indexOf(":");
    return at > 0 ? [[l.slice(0, at), l.slice(at + 1).trim()]] : [];
  });
  return { fields, body: text.slice(m[0].length) };
}

const shown = ["name", "description", "type", "domain", "status", "verification_status", "sensitivity", "updated", "date", "source", "author", "labels"];

export default async function Read({ searchParams }: { searchParams: Promise<{ id?: string; view?: string }> }) {
  const { id = "", view } = await searchParams;
  const page = await api<Page>(`/page?id=${encodeURIComponent(id)}`);
  if (!page) notFound();
  const all = (await api<Page[]>("/pages?q=")) ?? [];
  const names = new Map(all.flatMap((p) => [p.title, p.path.split("/").pop()!.replace(/\.md$/, "")].map((n) => [n.toLowerCase(), p.id] as const)));
  const { fields, body } = split(page.text ?? "");
  const props = fields.filter(([k, v]) => shown.includes(k) && v && v !== "[]");
  const source = view === "source";
  const href = (v?: string) => `/page?${new URLSearchParams({ id, ...(v && { view: v }) })}`;
  return (
    <Frame icon={page.inbox ? "inbox" : page.type === "skill" ? "skill" : "book"} title={page.title || page.id} about={page.path}>
      <div className="toolbar">
        <Link href={page.inbox ? "/kb/inbox" : page.type === "skill" ? "/kb/skills" : "/kb"}>← Back</Link>
        <Badges page={page} />
        <span className="grow" />
        <div className="segmented">
          <Link href={href()} aria-current={!source}>Formatted</Link>
          <Link href={href("source")} aria-current={source}>Source</Link>
        </div>
      </div>
      {!source && props.length > 0 && (
        <dl className="card props">
          {props.map(([k, v]) => (
            <div key={k}><dt>{k.replace("_", " ")}</dt><dd>{v.replace(/^\[|\]$/g, "")}</dd></div>
          ))}
        </dl>
      )}
      <article className="card">
        {source ? <pre style={{ margin: 0 }}>{page.text}</pre> : <Note text={body} find={(n) => names.get(n.trim().toLowerCase())} />}
      </article>
    </Frame>
  );
}
