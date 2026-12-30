import Link from "next/link";
import { cookies } from "next/headers";
import { COOKIE } from "../lib";
import { logout } from "../actions";
import "./style.css";

export const metadata = { title: "Hivestash", robots: { index: false, follow: false } };

export default async function Layout({ children }: { children: React.ReactNode }) {
  const signedIn = (await cookies()).has(COOKIE);
  return (
    <html lang="en">
      <body>
        <header>
          <Link href="/" className="brand">Hivestash</Link>
          {signedIn && (
            <nav>
              <Link href="/">Pages</Link>
              <Link href="/agents">Agents</Link>
              <form action={logout}><button className="plain">Sign out</button></form>
            </nav>
          )}
        </header>
        <main>{children}</main>
      </body>
    </html>
  );
}
