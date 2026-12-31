import { login } from "@/actions";
import Icon from "@/app/component/ui/icons";
import ThemeButton from "@/app/component/layout/theme";

export default async function Login({ searchParams }: { searchParams: Promise<{ error?: string }> }) {
  const { error } = await searchParams;
  return (
    <div className="signin">
      <div className="signin-theme"><ThemeButton /></div>
      <div className="signin-box stack">
        <div className="signin-title">
          <span className="logo"><Icon name="hive" /></span>
          <h1>Hivestash</h1>
          <p className="muted">Enter your password to access the panel</p>
        </div>
        <form action={login} className="card stack">
          {error && <p className="alert" role="alert">{error === "locked" ? "Too many attempts. Try again in 15 minutes." : "Wrong password."}</p>}
          <label className="field">Password
            <input type="password" name="password" autoComplete="current-password" required autoFocus />
          </label>
          <button className="btn primary">Sign in</button>
        </form>
      </div>
    </div>
  );
}
