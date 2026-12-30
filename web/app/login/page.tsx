import { login } from "../../actions";

export default async function Login({ searchParams }: { searchParams: Promise<{ error?: string }> }) {
  const { error } = await searchParams;
  return (
    <>
      <h1>Sign in</h1>
      {error && <p className="error">{error === "locked" ? "Too many attempts. Try again in 15 minutes." : "Wrong password."}</p>}
      <form action={login} className="row">
        <input type="password" name="password" placeholder="Owner password" autoComplete="current-password" required autoFocus />
        <button>Sign in</button>
      </form>
    </>
  );
}
