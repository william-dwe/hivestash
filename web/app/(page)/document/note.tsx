// Formats the small part of Markdown that notes use. Notes are untrusted, so this only
// ever builds React text: no HTML, no images, and no links except [[page]] ones inside the panel.
import Link from "next/link";

type Find = (name: string) => string | undefined; // page name -> id

function inline(text: string, find: Find) {
  return text.split(/(`[^`\n]+`|\*\*[^*\n]+\*\*|\[\[[^[\]\n]+\]\]|\[src:[0-9a-f]+\])/).map((part, i) => {
    if (i % 2 === 0) return part;
    if (part.startsWith("`")) return <code key={i}>{part.slice(1, -1)}</code>;
    if (part.startsWith("**")) return <strong key={i}>{part.slice(2, -2)}</strong>;
    if (part.startsWith("[src:")) return <Link key={i} className="cite" title="Read the original" href={`/document?id=${part.slice(5, 21)}`}>source {part.slice(5, 11)}</Link>;
    const [name, label = name] = part.slice(2, -2).split("|");
    const id = find(name);
    return id ? <Link key={i} href={`/document?id=${encodeURIComponent(id)}`}>{label}</Link> : part;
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
      out.push(<Tag key={key}>{inline(heading[2], find)}</Tag>);
    } else if (line.startsWith("```")) {
      i++;
      const code = take((l) => !l.startsWith("```"));
      i++;
      out.push(<pre key={key}><code>{code.join("\n")}</code></pre>);
    } else if (line.startsWith(">")) {
      out.push(<blockquote key={key}>{inline(take((l) => l.startsWith(">")).map((l) => l.slice(1).trim()).join(" "), find)}</blockquote>);
    } else if (line.startsWith("|")) {
      out.push(<pre key={key}>{take((l) => l.startsWith("|")).join("\n")}</pre>);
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
