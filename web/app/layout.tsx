import { cookies } from "next/headers";
import { COOKIE } from "@/lib";
import Sidebar from "./component/layout/sidebar";
import "./style.css";

export const metadata = { title: "Hivestash", robots: { index: false, follow: false } };
export const viewport = { width: "device-width", initialScale: 1 };

// Runs before the page is painted: the saved choice, or else what the device prefers.
const applyTheme = `try{var t=localStorage.getItem("hive-theme");document.documentElement.classList.toggle("dark",t?t==="dark":matchMedia("(prefers-color-scheme: dark)").matches)}catch(e){}`;

export default async function Layout({ children }: { children: React.ReactNode }) {
  const signedIn = (await cookies()).has(COOKIE);
  return (
    <html lang="en" suppressHydrationWarning>
      <head>
        <script dangerouslySetInnerHTML={{ __html: applyTheme }} />
      </head>
      <body>
        {signedIn ? (
          <div className="shell">
            <Sidebar />
            <main>{children}</main>
          </div>
        ) : (
          children
        )}
      </body>
    </html>
  );
}
