import { api, type Agent } from "../../lib";
import { revoke } from "../../actions";
import Frame from "../frame";
import Icon, { type IconName } from "../icons";
import { ChangePermission, Confirm, CreateKey, KeyValue, Secret } from "./forms";

const when = (at: string) => at.slice(0, 16).replace("T", " ");
const permissions = ["save", "capture", "maintain"];

function Row({ a }: { a: Agent }) {
  const permission = permissions.find((p) => a.scopes.includes(p)) ?? "";
  const sensitive = a.scopes.includes("sensitive");
  const choice = permission !== "save" && sensitive ? `${permission}+sensitive` : permission;
  return (
    <div className="key-row">
      <div className="who">
        <strong>{a.name || "unnamed"}</strong>
        <div className="muted">
          {a.key ? (a.used ? `used ${when(a.used)}` : "never used") : `${a.client} · renewed ${when(a.since)}`}
        </div>
      </div>
      {a.key && <KeyValue name={a.name} value={a.token ?? ""} />}
      <span className="grow" />
      {a.key ? (
        <ChangePermission key={choice} client={a.client} name={a.name} value={choice} />
      ) : (
        <>
          <span className={permission === "maintain" ? "badge warn" : "badge"}>{permission}</span>
          {sensitive && <span className="badge warn">sensitive</span>}
        </>
      )}
      <form action={revoke}>
        <input type="hidden" name="client" value={a.client} />
        <Confirm title={`Revoke ${a.name || a.client}?`} text="Whatever uses it loses access at once. This cannot be undone." action="Revoke">
          <Icon name="trash" />Revoke
        </Confirm>
      </form>
    </div>
  );
}

function List({ title, icon, about, agents, empty, children }: {
  title: string; icon: IconName; about: string; agents: Agent[]; empty: string; children?: React.ReactNode;
}) {
  return (
    <section className="card">
      <div className="card-head">
        <div>
          <h2 className="with-icon"><Icon name={icon} />{title}</h2>
          <p className="muted">{about}</p>
        </div>
        {children}
      </div>
      {agents.length === 0 && <p className="empty">{empty}</p>}
      {agents.map((a) => <Row key={a.client} a={a} />)}
    </section>
  );
}

export default async function Keys() {
  const agents = (await api<Agent[]>("/agents")) ?? [];
  const url = (await api<{ url: string }>("/endpoint"))?.url ?? "";
  return (
    <Frame icon="link" title="Endpoint & Key" about="Where agents connect, and what each one may do">
      <section className="card">
        <div className="card-head"><h2 className="with-icon"><Icon name="link" />MCP endpoint</h2></div>
        {url ? <Secret value={url} /> : <p className="alert">No private address is set.</p>}
        <p className="muted hint">Private address. Keys work only here.</p>
      </section>
      <List title="Agent keys" icon="key" about="Give each agent use its own key." empty="No keys yet."
        agents={agents.filter((a) => a.key)}>
        <CreateKey url={url} />
      </List>
      <List title="Signed-in apps" icon="apps" about="Apps that signed in with your password. To change one, revoke it and connect again."
        empty="No app is signed in." agents={agents.filter((a) => !a.key)} />
    </Frame>
  );
}
