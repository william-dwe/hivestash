import Form from "next/form";
import Link from "next/link";
import type { Page } from "@/lib";
import Frame from "../layout/frame";
import Icon, { type IconName } from "../ui/icons";
import { Applied, ColumnButton, FilterProvider, type FilterState } from "./column-filters";
import DocId from "./doc-id";
import { columns as filterColumns, href, type Key } from "./filters";

export type Column = { label: string; value: (p: Page) => React.ReactNode; filter?: Key };

// The sub-pages share this: a search section above a table of documents.
export default function Documents({ path, title, heading, noun, icon, pages, q, empty, columns = [], filters }: {
  path: string; title: string; heading: string; noun: string; icon: IconName; pages: Page[]; q: string; empty: string;
  columns?: Column[]; filters?: FilterState;
}) {
  // With filters in use the table keeps its headers even when they leave nothing, so that they can be changed.
  const found = filters?.total ?? pages.length;
  const list = (
    <section className="card">
      <div className="card-head">
        <h2>{q ? "Results" : noun} <span className="count">{pages.length}</span></h2>
        {filters && <Applied />}
      </div>
      {found === 0 ? (
        <p className="empty">{q ? "Nothing matches." : empty}</p>
      ) : (
        <div className="table-wrap">
          <table>
            <thead>
              <tr>
                <th>Name and ID</th>
                {columns.map((c) => (
                  <th key={c.label} aria-label={c.label || undefined}>
                    {c.filter ? <ColumnButton column={c.filter} label={c.label} /> : c.label}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {pages.map((p) => (
                <tr key={p.path}>
                  <td className="main">
                    <Link className="title" href={`/document?id=${encodeURIComponent(p.id)}`}>{p.title || p.id}</Link>
                    <div className="muted">{p.snippet || (p.source ?? p.path)}</div>
                    <DocId id={p.id} />
                  </td>
                  {columns.map((c) => <td key={c.label}>{c.value(p)}</td>)}
                </tr>
              ))}
              {pages.length === 0 && <tr><td className="main empty" colSpan={columns.length + 1}>Nothing matches these filters.</td></tr>}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
  return (
    <Frame icon={icon} title={title}>
      <section className="find">
        <h2>{heading}</h2>
        {/* The key refreshes the fields after Back or a change of filter. */}
        <Form action={path} role="search" key={filters ? href(path, q, filters.selection) : q}>
          <Icon name="search" />
          <input type="search" name="q" defaultValue={q} placeholder="Words, title or ID" aria-label={heading} />
          {filters && filterColumns.flatMap(({ key }) => filters.selection[key].map((v) => <input key={`${key}=${v}`} type="hidden" name={key} value={v} />))}
          <button className="btn primary">Search</button>
        </Form>
      </section>
      {filters ? <FilterProvider state={filters}>{list}</FilterProvider> : list}
    </Frame>
  );
}
