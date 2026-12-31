"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import Icon from "./icons";

export default function Nav() {
  const path = usePathname();
  return [
    { href: "/", label: "Pages", icon: "pages" as const, active: path === "/" || path === "/page" },
    { href: "/agents", label: "Agents", icon: "agents" as const, active: path === "/agents" },
  ].map((item) => (
    <Link key={item.href} href={item.href} className="nav" aria-label={item.label} aria-current={item.active ? "page" : undefined}>
      <Icon name={item.icon} />
      <span>{item.label}</span>
    </Link>
  ));
}
