import Link from "next/link";
import { notFound } from "next/navigation";
import { verify } from "@/actions";
import Frame from "@/app/component/layout/frame";
import Badges, { AssetBadge } from "@/app/component/ui/badges";
import Confirm from "@/app/component/ui/confirm";
import Icon from "@/app/component/ui/icons";
import { Feedback } from "@/app/component/ui/feedback";
import { api, listDocuments, type Movable, type Page } from "@/lib";
import ChangeAsset from "./change-asset";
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

export default async function Document({ searchParams }: { searchParams: Promise<{ id?: string; view?: string; error?: string }> }) {
  const { id = "", view, error } = await searchParams;
  const page = await api<Page>(`/page?id=${encodeURIComponent(id)}`);
  if (!page) notFound();
  const [all, movable] = await Promise.all([listDocuments("wiki", ""), api<Movable>(`/move?path=${encodeURIComponent(page.path)}`)]);
  // What a link may call a page, as in the validator. Later entries win, so an id or title beats another page's alias.
  const names = new Map([
    ...all.flatMap((p) => (p.aliases ?? []).map((n) => [n.toLowerCase(), p.id] as const)),
    ...all.map((p) => [p.path.split("/").pop()!.replace(/\.md$/, "").toLowerCase(), p.id] as const),
    ...all.map((p) => [p.title.toLowerCase(), p.id] as const),
    ...all.map((p) => [p.id.toLowerCase(), p.id] as const),
  ]);
  const { fields, body } = split(page.text ?? "");
  const raw = page.path.startsWith("raw/") || page.inbox;
  const origin: [string, string][] = [["source", page.source ?? ""], ["author", page.author ?? ""], ["date", page.date ?? ""]];
  const props = [...fields, ...(raw ? origin : [])].filter(([k, v]) => shown.includes(k) && v && v !== "[]");
  const wiki = page.path.startsWith("wiki/");
  const verified = page.verification === "verified";
  const back = wiki ? "/kb/wiki" : raw ? "/kb/raw" : "/kb/skills";
  const source = view === "source";
  const href = (v?: string) => `/document?${new URLSearchParams({ id, ...(v && { view: v }) })}`;
  return (
    <Feedback>
    <Frame icon={wiki ? "pages" : raw ? "inbox" : "skill"} title={page.title || page.id} about={page.path}>
      {error && (
        <p className="alert" role="alert">
          {error === "changed" ? "The page changed while you were reading it. Read it again before verifying." : "That could not be saved."}
        </p>
      )}
      <div className="toolbar">
        <Link href={back}>← Back</Link>
        {wiki && <span className={verified ? "badge good" : "badge"}>{page.verification || "unverified"}</span>}
        <AssetBadge asset={page.asset} />
        <Badges page={page} />
        <span className="grow" />
        <div className="segmented">
          <Link href={href()} aria-current={!source}>Formatted</Link>
          <Link href={href("source")} aria-current={source}>Source</Link>
        </div>
        {movable && <ChangeAsset item={movable} asset={page.asset} />}
        {wiki && (
          <form action={verify}>
            <input type="hidden" name="id" value={page.id} />
            <input type="hidden" name="version" value={page.version} />
            <input type="hidden" name="verified" value={String(!verified)} />
            {verified ? (
              <Confirm title="Mark as unverified?" text="The page goes back to waiting for your review." action="Mark unverified">
                Mark unverified
              </Confirm>
            ) : (
              <Confirm title="Verify this page?" tone="primary" action="Verify"
                text="You confirm the whole page as it reads now. Check its sources first.">
                <Icon name="check" />Mark verified
              </Confirm>
            )}
          </form>
        )}
      </div>
      {!source && props.length > 0 && (
        <dl className="card props">
          {props.map(([k, v]) => (
            <div key={k}><dt>{k.replace("_", " ")}</dt><dd>{v.replace(/^\[|\]$/g, "")}</dd></div>
          ))}
        </dl>
      )}
      <article className="card">
        {!page.text ? <p className="empty">This file is not text, so it cannot be shown here.</p> : source ? <pre style={{ margin: 0 }}>{page.text}</pre> : <Note text={body} find={(n) => names.get(n.trim().toLowerCase())} />}
      </article>
    </Frame>
    </Feedback>
  );
}
