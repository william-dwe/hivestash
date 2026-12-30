import { api, type Agent } from "../../lib";
import { revoke } from "../../actions";

export default async function Agents() {
  const agents = (await api<Agent[]>("/agents")) ?? [];
  return (
    <>
      <h1>Agents</h1>
      {agents.length === 0 && <p>No agent is signed in.</p>}
      <ul className="list">
        {agents.map((a) => (
          <li key={a.client}>
            <strong>{a.name || "unnamed"}</strong>
            <div className="meta">{a.client}</div>
            <div className="meta">{a.scopes.join(", ")} · last renewed {a.since.slice(0, 16).replace("T", " ")}</div>
            <form action={revoke}>
              <input type="hidden" name="client" value={a.client} />
              <button>Revoke</button>
            </form>
          </li>
        ))}
      </ul>
    </>
  );
}
