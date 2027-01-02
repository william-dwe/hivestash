"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { logout } from "@/actions";
import Icon from "../ui/icons";

const kb = [
  { href: "/kb/raw", label: "Raw", icon: "inbox" as const },
  { href: "/kb/wiki", label: "Wiki", icon: "pages" as const },
  { href: "/kb/skills", label: "Skills", icon: "skill" as const },
];

export default function Sidebar() {
  const path = usePathname();
  const [open, setOpen] = useState(false);
  useEffect(() => setOpen(false), [path]);
  const inKb = path.startsWith("/kb") || path === "/document";
  const link = (href: string) => ({ href, className: "nav", onClick: () => setOpen(false), "aria-current": path === href ? ("page" as const) : undefined });
  return (
    <aside className="sidebar pane">
      <div className="lights" aria-hidden="true"><i /><i /><i /></div>
      <div className="bar">
        <div className="brand">
          <span className="logo"><Icon name="hive" /></span>
          <div>
            <strong>Hivestash</strong>
            <span className="muted">agent memory</span>
          </div>
        </div>
        <button className="btn icon ghost burger" aria-label="Menu" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          <Icon name={open ? "close" : "menu"} />
        </button>
      </div>
      <div id="menu" className={open ? "menu open" : "menu"}>
        <nav aria-label="Main">
          <Link {...link("/keys")}><Icon name="link" />Endpoint &amp; Key</Link>
          <Link {...link("/review")}><Icon name="review" />Review</Link>
          <div className="nav-group">
            <Link {...link("/kb/wiki")} aria-current={inKb ? "page" : undefined}>
              <Icon name="book" />Knowledge Base
              <span className="chevron"><Icon name="chevron" /></span>
            </Link>
            {inKb && (
              <div className="subnav">
                {kb.map((i) => <Link key={i.href} {...link(i.href)}><Icon name={i.icon} />{i.label}</Link>)}
              </div>
            )}
          </div>
        </nav>
        <form action={logout} className="sidebar-foot">
          <button className="btn ghost small"><Icon name="out" />Sign out</button>
        </form>
      </div>
    </aside>
  );
}
