import { api, type Page } from "../../../lib";
import { Documents, Header } from "../documents";

export default async function Inbox() {
  const pages = ((await api<Page[]>("/pages?q=")) ?? []).filter((p) => p.inbox);
  return (
    <>
      <Header current="/kb/inbox" />
      <Documents pages={pages} icon="inbox" empty="No notes are waiting." />
    </>
  );
}
