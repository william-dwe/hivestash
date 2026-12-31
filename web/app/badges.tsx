import type { Page } from "../lib";

export default function Badges({ page }: { page: Page }) {
  return (
    <>
      {page.sensitive && <span className="badge warn">sensitive</span>}
      {page.inbox && <span className="badge busy">unprocessed</span>}
    </>
  );
}
