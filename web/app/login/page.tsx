import { login } from "../../actions";
import Icon from "../icons";

export default async function Login({ searchParams }: { searchParams: Promise<{ error?: string }> }) {
  const { error } = await searchParams;
  return (
    <div className="card center">
      <span className="tile"><Icon name="hive" /></span>
      <h1>Hivestash</h1>
      <p className="meta">Sign in with the owner password.</p>
      {error && <p className="error">{error === "locked" ? "Too many attempts. Try again in 15 minutes." : "Wrong password."}</p>}
      <form action={login}>
        <input type="password" name="password" placeholder="Owner password" aria-label="Owner password" autoComplete="current-password" required autoFocus />
        <button className="btn">Sign in</button>
      </form>
    </div>
  );
}
