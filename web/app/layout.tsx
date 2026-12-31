import Link from "next/link";
import { cookies } from "next/headers";
import { COOKIE } from "../lib";
import { logout } from "../actions";
import Icon from "./icons";
import Nav from "./nav";
import "./style.css";

export const metadata = { title: "Hivestash", robots: { index: false, follow: false } };

export default async function Layout({ children }: { children: React.ReactNode }) {
  const signedIn = (await cookies()).has(COOKIE);
  return (
    <html lang="en">
      <body>
        {signedIn ? (
          <div className="shell">
            <aside className="sidebar">
              <div className="dots" aria-hidden="true"><i /><i /><i /></div>
              <Link href="/" className="logo"><span className="tile"><Icon name="hive" /></span>Hivestash</Link>
              <nav aria-label="Main"><Nav /></nav>
              <form action={logout}>
                <button className="nav" aria-label="Sign out"><Icon name="out" /><span>Sign out</span></button>
              </form>
            </aside>
            <main>{children}</main>
          </div>
        ) : (
          <main>{children}</main>
        )}
      </body>
    </html>
  );
}
