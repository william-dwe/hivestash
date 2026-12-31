import { api, type Agent } from "../../lib";
import { revoke } from "../../actions";
import Icon from "../icons";

export default async function Agents() {
  const agents = (await api<Agent[]>("/agents")) ?? [];
  return (
    <>
      <div className="heading">
        <h1>Agents</h1>
        <p>Who can reach your knowledge base. Revoking signs an agent out.</p>
      </div>
      <div className="card" style={{ padding: 0 }}>
        {agents.length === 0 && <div className="empty">No agent is signed in.</div>}
        <ul className="list">
          {agents.map((a) => (
            <li key={a.client}>
              <span className="icon"><Icon name="agents" /></span>
              <div className="grow">
                <strong>{a.name || "unnamed"}</strong>
                {a.scopes.filter((s) => s !== "offline_access").map((s) => (
                  <span key={s} className={s === "sensitive" || s === "maintain" ? "badge warn" : "badge"}>{s}</span>
                ))}
                <div className="meta">{a.client}</div>
                <div className="meta">Last renewed {a.since.slice(0, 16).replace("T", " ")}</div>
              </div>
              <form action={revoke}>
                <input type="hidden" name="client" value={a.client} />
                <button className="btn quiet small">Revoke</button>
              </form>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}
