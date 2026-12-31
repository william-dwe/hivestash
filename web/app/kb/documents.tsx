import Link from "next/link";
import { api, type Page } from "../../lib";
import Frame from "../frame";
import Icon, { type IconName } from "../icons";

export type Column = { label: string; value: (p: Page) => React.ReactNode };

// One kind of document, listed or searched.
export async function list(kind: "raw" | "wiki" | "skill", q: string) {
  return (await api<Page[]>(`/pages?${new URLSearchParams({ kind, q })}`)) ?? [];
}

// The sub-pages share this: a search box above a table of documents.
export default function Documents({ path, title, about, icon, pages, q, empty, columns = [], filters }: {
  path: string; title: string; about: string; icon: IconName; pages: Page[]; q: string; empty: string;
  columns?: Column[]; filters?: React.ReactNode;
}) {
  return (
    <Frame icon={icon} title={title} about={about}>
      {filters}
      <section className="card">
        <div className="card-head">
          <h2 className="with-icon"><Icon name={icon} />{q ? "Results" : title} <span className="count">{pages.length}</span></h2>
          <form className="inline-form end" action={path}>
            <input name="q" defaultValue={q} placeholder={`Search ${title.toLowerCase()}`} aria-label={`Search ${title.toLowerCase()}`} />
            <button className="btn primary">Search</button>
          </form>
        </div>
        {pages.length === 0 ? (
          <p className="empty">{q ? "Nothing matches." : empty}</p>
        ) : (
          <div className="table-wrap">
            <table>
              <thead>
                <tr><th>Name</th>{columns.map((c) => <th key={c.label}>{c.label}</th>)}</tr>
              </thead>
              <tbody>
                {pages.map((p) => (
                  <tr key={p.path}>
                    <td className="main">
                      <Link className="title" href={`/page?id=${encodeURIComponent(p.id)}`}>{p.title || p.id}</Link>
                      <div className="muted">{p.snippet || (p.source ?? p.path)}</div>
                    </td>
                    {columns.map((c) => <td key={c.label}>{c.value(p)}</td>)}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </Frame>
  );
}
