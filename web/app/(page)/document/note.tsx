// Formats the small part of Markdown that notes use. Notes are untrusted, so this only
// ever builds React text: no HTML, no images, and no links except [[page]] ones inside the panel.
import Link from "next/link";

type Find = (name: string) => string | undefined; // page name -> id

// The id of a heading, so that [[page#section]] can go to it.
const anchor = (heading: string) => "section-" + heading.toLowerCase().replace(/[^\p{L}\p{N}]+/gu, " ").trim().replaceAll(" ", "-");

// The forms of [[name#section|label]] are those the validator accepts (server/internal/vault/validate.go),
// with a limit on length and no "[" in the name so that a hostile note cannot make this slow.
// A table is shown as it was typed, apart from its links.
function inline(text: string, find: Find, table = false): React.ReactNode[] {
  return text.split(/(`[^`\n]+`|\*\*[^*\n]+\*\*|\[\[[^[\]|#]{1,200}(?:#[^[\]|]{0,200})?(?:\|[^[\]]{0,200})?\]\]|\[src:[0-9a-f]+\])/).map((part, i) => {
    if (i % 2 === 0 || (table && !/^(\[\[|\*\*)/.test(part))) return part;
    if (part.startsWith("`")) return <code key={i}>{part.slice(1, -1)}</code>;
    if (table && part.startsWith("**")) return ["**", ...inline(part.slice(2, -2), find, true), "**"];
    if (part.startsWith("**")) return <strong key={i}>{inline(part.slice(2, -2), find)}</strong>;
    if (part.startsWith("[src:")) return <Link key={i} className="cite" title="Read the original" href={`/document?id=${part.slice(5, 21)}`}>source {part.slice(5, 11)}</Link>;
    const [, page, name, section, label] = /^\[\[(([^\]|#]+)(?:#([^\]|]*))?)(?:\|([^\]]*))?\]\]$/.exec(part)!;
    const id = find(name);
    return id ? <Link key={i} href={`/document?id=${encodeURIComponent(id)}${section ? "#" + encodeURIComponent(anchor(section)) : ""}`}>{label || page}</Link> : part;
  });
}

const item = /^\s*([-*]|\d+\.)\s+/;
const block = /^(#{1,6}\s|```|>|\s*([-*]|\d+\.)\s+|\|)/;

export default function Note({ text, find }: { text: string; find: Find }) {
  const lines = text.split("\n");
  const out: React.ReactNode[] = [];
  let i = 0;
  const take = (keep: (line: string) => boolean) => {
    const from = i;
    while (i < lines.length && keep(lines[i])) i++;
    return lines.slice(from, i);
  };
  while (i < lines.length) {
    const line = lines[i], key = i;
    const heading = /^(#{1,6})\s+(.*)/.exec(line);
    if (!line.trim()) {
      i++;
    } else if (heading) {
      i++;
      const Tag = heading[1].length < 3 ? "h2" : heading[1].length === 3 ? "h3" : "h4";
      out.push(<Tag key={key} id={anchor(heading[2])}>{inline(heading[2], find)}</Tag>);
    } else if (line.startsWith("```")) {
      i++;
      const code = take((l) => !l.startsWith("```"));
      i++;
      out.push(<pre key={key}><code>{code.join("\n")}</code></pre>);
    } else if (line.startsWith(">")) {
      out.push(<blockquote key={key}>{inline(take((l) => l.startsWith(">")).map((l) => l.slice(1).trim()).join(" "), find)}</blockquote>);
    } else if (line.startsWith("|")) {
      out.push(<pre key={key}>{inline(take((l) => l.startsWith("|")).join("\n"), find, true)}</pre>);
    } else if (item.test(line)) {
      const List = /^\s*\d/.test(line) ? "ol" : "ul";
      const items: string[] = [];
      for (const l of take((l) => item.test(l) || /^\s+\S/.test(l))) {
        if (item.test(l)) items.push(l.replace(item, ""));
        else items[items.length - 1] += " " + l.trim();
      }
      out.push(<List key={key}>{items.map((t, n) => <li key={n}>{inline(t, find)}</li>)}</List>);
    } else {
      i++;
      const rest = take((l) => l.trim() !== "" && !block.test(l));
      out.push(<p key={key} style={{ whiteSpace: "pre-line" }}>{inline([line, ...rest].join("\n"), find)}</p>);
    }
  }
  return <div className="prose">{out}</div>;
}
