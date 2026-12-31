import { api, type Page } from "../../../lib";
import Frame from "../../frame";
import { Documents, state } from "../documents";

export default async function Inbox() {
  const pages = ((await api<Page[]>("/pages?q=")) ?? []).filter((p) => p.inbox);
  return (
    <Frame icon="inbox" title="Inbox" about="Saved notes waiting to become wiki pages">
      <Documents heading="Notes" icon="inbox" pages={pages} empty="No notes are waiting." columns={[state]} />
    </Frame>
  );
}
