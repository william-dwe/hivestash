import Form from "next/form";
import Icon from "../ui/icons";

// The search section at the top of a Knowledge Base page. Children are further fields to send along.
export default function Find({ path, heading, q, children }: {
  path: string; heading: string; q: string; children?: React.ReactNode;
}) {
  return (
    <section className="find">
      <h2>{heading}</h2>
      <Form action={path} role="search">
        <Icon name="search" />
        <input type="search" name="q" defaultValue={q} placeholder="Words, title or ID" aria-label={heading} />
        {children}
        <button className="btn primary">Search</button>
      </Form>
    </section>
  );
}
