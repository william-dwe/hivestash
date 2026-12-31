import { cookies } from "next/headers";
import { COOKIE } from "../lib";
import Sidebar from "./sidebar";
import "./style.css";

export const metadata = { title: "Hivestash", robots: { index: false, follow: false } };

export default async function Layout({ children }: { children: React.ReactNode }) {
  const signedIn = (await cookies()).has(COOKIE);
  return (
    <html lang="en">
      <body>
        {signedIn ? (
          <div className="shell">
            <Sidebar />
            <main>{children}</main>
          </div>
        ) : (
          <main>{children}</main>
        )}
      </body>
    </html>
  );
}
