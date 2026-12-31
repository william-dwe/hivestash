import Link from "next/link";
import type { Page } from "../../lib";
import Badges from "../badges";
import Icon, { type IconName } from "../icons";

// One card holding a table of notes. "columns" adds to the note's own column.
export function Documents({ heading, icon, pages, empty, columns = [], form }: {
  heading: string; icon: IconName; pages: Page[]; empty: string;
  columns?: { label: string; value: (p: Page) => React.ReactNode }[]; form?: React.ReactNode;
}) {
  return (
    <section className="card">
      <div className="card-head">
        <h2 className="with-icon"><Icon name={icon} />{heading} <span className="count">{pages.length}</span></h2>
        {form}
      </div>
      {pages.length === 0 ? (
        <p className="empty">{empty}</p>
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
                    <div className="muted">{p.snippet || p.path}</div>
                  </td>
                  {columns.map((c) => <td key={c.label}>{c.value(p)}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </section>
  );
}

export const state = { label: "State", value: (p: Page) => <Badges page={p} /> };
