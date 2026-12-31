import { api, type Agent } from "../../lib";
import { revoke, setPermission } from "../../actions";
import Icon from "../icons";
import { Confirm, Copy, NewKey } from "./forms";

const when = (at: string) => at.slice(0, 16).replace("T", " ");
const permissions = ["save", "capture", "maintain"];

function Row({ a }: { a: Agent }) {
  const permission = permissions.find((p) => a.scopes.includes(p)) ?? "";
  const sensitive = a.scopes.includes("sensitive");
  return (
    <li>
      <span className="icon"><Icon name={a.key ? "key" : "agents"} /></span>
      <div className="grow">
        <strong>{a.name || "unnamed"}</strong>
        <span className={permission === "maintain" ? "badge warn" : "badge"}>{permission}</span>
        {sensitive && <span className="badge warn">sensitive</span>}
        <div className="meta">{a.client}</div>
        <div className="meta">
          {a.key ? `Created ${when(a.since)} · ${a.used ? `last used ${when(a.used)}` : "never used"}` : `Last renewed ${when(a.since)}`}
        </div>
        {a.key && (
          <form action={setPermission} className="actions" key={a.scopes.join()}>
            <input type="hidden" name="client" value={a.client} />
            <select name="permission" className="small" aria-label={`Permission for ${a.name}`} defaultValue={permission}>
              {permissions.map((p) => <option key={p}>{p}</option>)}
            </select>
            <label className="check"><input type="checkbox" name="sensitive" defaultChecked={sensitive} />sensitive</label>
            <button className="btn quiet small">Save</button>
          </form>
        )}
      </div>
      <form action={revoke}>
        <input type="hidden" name="client" value={a.client} />
        <Confirm question={`Revoke ${a.name || a.client}? It loses access at once.`}>Revoke</Confirm>
      </form>
    </li>
  );
}

function List({ agents, empty }: { agents: Agent[]; empty: string }) {
  return (
    <div className="card" style={{ padding: 0 }}>
      {agents.length === 0 && <div className="empty">{empty}</div>}
      <ul className="list">{agents.map((a) => <Row key={a.client} a={a} />)}</ul>
    </div>
  );
}

export default async function Keys() {
  const agents = (await api<Agent[]>("/agents")) ?? [];
  const url = (await api<{ url: string }>("/endpoint"))?.url ?? "";
  return (
    <>
      <div className="heading">
        <h1>Endpoint &amp; Key</h1>
        <p>Where agents connect, and what each one may do.</p>
      </div>
      <div className="card">
        <strong>MCP endpoint</strong>
        <p className="meta">Private address. Keys work only here.</p>
        {url ? <Copy text={url} /> : <p className="error">No private address is set.</p>}
      </div>
      <h2 className="section">New key</h2>
      <NewKey url={url} />
      <h2 className="section">Keys</h2>
      <List agents={agents.filter((a) => a.key)} empty="No keys yet. Give each agent use its own." />
      <h2 className="section">Signed-in apps</h2>
      <p className="meta">Apps that signed in with your password. To change what one may do, revoke it and connect again.</p>
      <List agents={agents.filter((a) => !a.key)} empty="No app is signed in." />
    </>
  );
}
