"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { logout } from "../actions";
import Icon from "./icons";

const items = [
  { href: "/keys", label: "Endpoint & Key", icon: "key" as const },
  { href: "/kb", label: "Knowledge Base", icon: "book" as const },
  { href: "/kb/inbox", label: "Inbox", icon: "inbox" as const, sub: true },
  { href: "/kb/skills", label: "Skills", icon: "skill" as const, sub: true },
];

export default function Sidebar() {
  const path = usePathname();
  const [open, setOpen] = useState(false);
  useEffect(() => setOpen(false), [path]);
  return (
    <aside className="sidebar">
      <div className="dots" aria-hidden="true"><i /><i /><i /></div>
      <div className="top">
        <Link href="/keys" className="logo"><span className="tile"><Icon name="hive" /></span>Hivestash</Link>
        <button className="burger" aria-label="Menu" aria-expanded={open} aria-controls="menu" onClick={() => setOpen(!open)}>
          <Icon name={open ? "close" : "menu"} />
        </button>
      </div>
      <div id="menu" className={open ? "menu open" : "menu"}>
        <nav aria-label="Main">
          {items.map((i) => (
            <Link key={i.href} href={i.href} className={i.sub ? "nav sub" : "nav"} onClick={() => setOpen(false)}
              aria-current={path === i.href ? "page" : undefined}>
              <Icon name={i.icon} />
              {i.label}
            </Link>
          ))}
        </nav>
        <form action={logout}>
          <button className="nav"><Icon name="out" />Sign out</button>
        </form>
      </div>
    </aside>
  );
}
