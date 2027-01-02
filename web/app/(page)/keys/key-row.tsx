import { revoke } from "@/actions";
import { AssetBadge } from "@/app/component/ui/badges";
import Confirm from "@/app/component/ui/confirm";
import Icon from "@/app/component/ui/icons";
import type { Agent } from "@/lib";
import { general } from "./asset-names";
import EditKey from "./edit-key";
import KeyValue from "./key-value";
import { SetupButton } from "./setup";

const when = (at: string) => at.slice(0, 16).replace("T", " ");
const roleNames: Record<string, string> = { reader: "Reader", writer: "Writer" };

export default function KeyRow({ a, url, assets }: { a: Agent; url: string; assets: string[] }) {
  const roles = a.roles ?? [], held = [...(a.assets ?? [])].sort((x, y) => Number(y === general) - Number(x === general));
  const sensitive = a.scopes.includes("sensitive");
  return (
    <div className="key-row">
      <div className="who">
        <strong>{a.name || "unnamed"}</strong>
        <div className="muted">
          {a.key ? (a.used ? `used ${when(a.used)}` : "never used") : `${a.client} · renewed ${when(a.since)}`}
        </div>
      </div>
      {a.key && <KeyValue name={a.name} value={a.token ?? ""} />}
      <div className="holds">
        <div>
          {roles.map((r) => <span key={r} className="badge">{roleNames[r] ?? r}</span>)}
          {sensitive && <span className="badge warn">Sensitive</span>}
        </div>
        <div>
          {held.map((h) => <AssetBadge key={h} asset={h} />)}
          {held.length === 0 && <span className="badge warn">Assets not set</span>}
        </div>
      </div>
      <div className="row-buttons">
        {a.key && <EditKey client={a.client} name={a.name} assets={assets} value={{ roles, assets: held, sensitive }} />}
        {a.token && <SetupButton name={a.name} value={a.token} url={url} />}
        <form action={revoke}>
          <input type="hidden" name="client" value={a.client} />
          <Confirm title={`Revoke ${a.name || a.client}?`} text="Whatever uses it loses access at once. This cannot be undone." action="Revoke">
            <Icon name="trash" />Revoke
          </Confirm>
        </form>
      </div>
    </div>
  );
}
