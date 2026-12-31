import Link from "next/link";
import type { Page } from "../../lib";
import Badges from "../badges";
import Icon from "../icons";

const tabs = [
  { href: "/kb", label: "Wiki" },
  { href: "/kb/inbox", label: "Inbox" },
  { href: "/kb/skills", label: "Skills" },
];

export function Header({ current }: { current: string }) {
  return (
    <>
      <div className="heading">
        <h1>Knowledge Base</h1>
        <p>What your agents know: wiki pages, notes waiting to be processed, and skills.</p>
      </div>
      <nav className="tabs" aria-label="Knowledge Base">
        {tabs.map((t) => (
          <Link key={t.href} href={t.href} aria-current={t.href === current ? "page" : undefined}>{t.label}</Link>
        ))}
      </nav>
    </>
  );
}

export function Documents({ pages, icon, empty }: { pages: Page[]; icon: "pages" | "inbox" | "skill"; empty: string }) {
  return (
    <div className="card" style={{ padding: 0 }}>
      {pages.length === 0 && <div className="empty">{empty}</div>}
      <ul className="list">
        {pages.map((p) => (
          <li key={p.path}>
            <span className="icon"><Icon name={icon} /></span>
            <div className="grow">
              <Link className="title" href={`/page?id=${encodeURIComponent(p.id)}`}>{p.title || p.id}</Link>
              <Badges page={p} />
              <div className="meta">{p.inbox || p.type === "skill" ? p.path : `${p.type} · ${p.domain} · ${p.verification}`}</div>
              {p.snippet && <div>{p.snippet}</div>}
            </div>
          </li>
        ))}
      </ul>
    </div>
  );
}
