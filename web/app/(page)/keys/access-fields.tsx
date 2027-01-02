"use client";

import AssetPicker from "@/app/component/ui/asset-picker";

export type Access = { roles: string[]; assets: string[]; sensitive: boolean };

const roles = [["reader", "Reader", "Search and read"], ["writer", "Writer", "Add notes"]] as const;

// What an agent may do and whose notes it works with. Create key and Edit share it.
export default function AccessFields({ assets, value, onChange }: { assets: string[]; value: Access; onChange: (next: Access) => void }) {
  return (
    <div className="access stack">
      <fieldset>
        <legend>Roles</legend>
        <p className="muted">What the agent may do. Choose at least one.</p>
        <div className="access-cards">
          {roles.map(([role, title, about]) => (
            <label key={role} className="access-card">
              <input type="checkbox" checked={value.roles.includes(role)}
                onChange={(e) => onChange({ ...value, roles: roles.map(([r]) => r as string).filter((r) => (r === role ? e.target.checked : value.roles.includes(r))) })} />
              <span><strong>{title}</strong><small>{about}</small></span>
            </label>
          ))}
        </div>
      </fieldset>
      <fieldset>
        <legend>Assets</legend>
        <p className="muted">
          {assets.length > 0 ? "Whose notes the agent works with. Without one it finds nothing."
            : "The config of your hivestash-db lists no assets, so the agent will find nothing."}
        </p>
        {assets.length > 0 && <AssetPicker assets={assets} chosen={value.assets} onChange={(chosen) => onChange({ ...value, assets: chosen })} />}
      </fieldset>
      <label className="access-sensitive">
        <input type="checkbox" checked={value.sensitive} onChange={(e) => onChange({ ...value, sensitive: e.target.checked })} />
        <span><strong>Include sensitive notes</strong><small>The agent's model provider will receive them.</small></span>
      </label>
    </div>
  );
}
