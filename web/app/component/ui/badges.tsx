import type { Page } from "@/lib";
import { tone } from "./asset";

export default function Badges({ page }: { page: Page }) {
  return (
    <>
      {page.sensitive && <span className="badge warn">sensitive</span>}
      {page.inbox && <span className="badge busy">unprocessed</span>}
    </>
  );
}

// Without an asset only the owner sees it.
export function AssetBadge({ asset }: { asset?: string }) {
  return asset ? <span className={`badge ${tone(asset)}`}>{asset}</span> : <span className="badge warn">No asset</span>;
}
