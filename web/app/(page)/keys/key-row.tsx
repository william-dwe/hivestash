import { revoke } from "@/actions";
import Confirm from "@/app/component/ui/confirm";
import Icon from "@/app/component/ui/icons";
import type { Agent } from "@/lib";
import KeyValue from "./key-value";
import { ChangePermission } from "./permission";
import { SetupButton } from "./setup";

const when = (at: string) => at.slice(0, 16).replace("T", " ");
const permissions = ["read", "capture", "save", "maintain"];
// The words of the dropdown (permission.tsx). Maintain has no tools of its own yet, so it reads as capture.
const words: Record<string, string> = { read: "Read only", capture: "Read and write", maintain: "Read and write", save: "Only add notes" };

export default function KeyRow({ a, url }: { a: Agent; url: string }) {
  const permission = permissions.find((p) => a.scopes.includes(p)) ?? "";
  const sensitive = a.scopes.includes("sensitive");
  const listed = permission === "maintain" ? "capture" : permission;
  const choice = listed !== "save" && sensitive ? `${listed}+sensitive` : listed;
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
          <span className="badge">{words[permission] ?? permission}</span>
          {sensitive && <span className="badge warn">sensitive</span>}
        </>
      )}
      <div className="row-buttons">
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
