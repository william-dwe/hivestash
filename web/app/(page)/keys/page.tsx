import Frame from "@/app/component/layout/frame";
import Icon, { type IconName } from "@/app/component/ui/icons";
import Secret from "@/app/component/ui/secret";
import { api, listAssets, type Agent } from "@/lib";
import CreateKey from "./create-key";
import KeyRow from "./key-row";

function List({ title, icon, about, agents, url, assets, empty, children }: {
  title: string; icon: IconName; about: string; agents: Agent[]; url: string; assets: string[]; empty: string; children?: React.ReactNode;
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
      {agents.map((a) => <KeyRow key={a.client} a={a} url={url} assets={assets} />)}
    </section>
  );
}

export default async function Keys() {
  const agents = (await api<Agent[]>("/agents")) ?? [];
  const url = (await api<{ url: string }>("/endpoint"))?.url ?? "";
  const assets = await listAssets();
  return (
    <Frame icon="link" title="Endpoint & Key" about="Where agents connect, and what each one may do">
      <section className="card">
        <div className="card-head"><h2 className="with-icon"><Icon name="link" />MCP endpoint</h2></div>
        {url ? <Secret what="the address" value={url} /> : <p className="alert">No private address is set.</p>}
        <p className="muted hint">Private address. Keys work only here.</p>
      </section>
      <List title="Agent keys" icon="key" about="Give each agent use its own key." empty="No keys yet." url={url} assets={assets}
        agents={agents.filter((a) => a.key)}>
        <CreateKey url={url} assets={assets} />
      </List>
      <List title="Signed-in apps" icon="apps" about="Apps that signed in. To change one, revoke it and connect again."
        empty="No app is signed in." url={url} assets={assets} agents={agents.filter((a) => !a.key)} />
    </Frame>
  );
}
