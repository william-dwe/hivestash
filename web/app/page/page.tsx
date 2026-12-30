import { notFound } from "next/navigation";
import { api, type Page } from "../../lib";
import Badges from "../badges";

export default async function Read({ searchParams }: { searchParams: Promise<{ id?: string }> }) {
  const page = await api<Page>(`/page?id=${encodeURIComponent((await searchParams).id ?? "")}`);
  if (!page) notFound();
  // Notes are untrusted: shown as plain text, never rendered as Markdown or HTML.
  return (
    <>
      <h1>{page.title || page.id}<Badges page={page} /></h1>
      <p className="meta">{page.path}</p>
      <pre>{page.text}</pre>
    </>
  );
}
