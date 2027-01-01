import Sidebar from "../component/layout/sidebar";

// The menu beside every signed-in page. Sign-in is outside this folder, so it never has one.
export default function SignedIn({ children }: { children: React.ReactNode }) {
  return (
    <div className="shell">
      <Sidebar />
      <main>{children}</main>
    </div>
  );
}
