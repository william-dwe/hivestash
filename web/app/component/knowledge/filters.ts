// The column filters of the Knowledge Base. Values combine with "or" within a column and "and" between columns.
// A column with nothing selected is not filtered: every box in it shows as ticked.

export const columns = [
  { key: "type", label: "Type" },
  { key: "domain", label: "Domain" },
  { key: "asset", label: "Asset" },
  { key: "review", label: "Review" },
] as const;

export type Key = (typeof columns)[number]["key"];
export type Selection = Record<Key, string[]>;
export type Option = { value: string; label: string; count: number };
export type Options = Partial<Record<Key, Option[]>>; // of the columns the page has
type Row = { type: string; domain: string; verification: string; asset?: string };

const reviews = ["verified", "unverified"];
const valueOf = (p: Row, key: Key) => (key === "review" ? (p.verification === "verified" ? "verified" : "unverified") : p[key] ?? "");

// An empty type, domain or asset stands for the pages that have none.
export const name = (key: Key, value: string) =>
  value === "" ? "(none)" : key === "domain" || key === "asset" ? value : value[0].toUpperCase() + value.slice(1);

// Only the keys that the page has a column for count.
export function read(query: Partial<Record<string, string | string[]>>, keys: Key[] = columns.map((c) => c.key)): Selection {
  const list = (key: Key) => (keys.includes(key) ? [...new Set([query[key] ?? []].flat())] : []);
  return { type: list("type"), domain: list("domain"), asset: list("asset"), review: list("review").filter((v) => reviews.includes(v)) };
}

export function filtered<T extends Row>(pages: T[], sel: Selection): T[] {
  return pages.filter((p) => columns.every(({ key }) => sel[key].length === 0 || sel[key].includes(valueOf(p, key))));
}

// The values of one column, counted over the search results before any filter.
export function options(pages: Row[], sel: Selection, key: Key): Option[] {
  const counts = new Map<string, number>();
  for (const p of pages) counts.set(valueOf(p, key), (counts.get(valueOf(p, key)) ?? 0) + 1);
  // A selected value stays listed when the search has none of it, so that it can be unticked.
  for (const v of sel[key]) if (!counts.has(v)) counts.set(v, 0);
  const values = key === "review"
    ? (counts.size ? reviews : [])
    : [...counts.keys()].sort((a, b) => Number(a === "") - Number(b === "") || counts.get(b)! - counts.get(a)! || a.localeCompare(b));
  return values.map((value) => ({ value, label: name(key, value), count: counts.get(value) ?? 0 }));
}

export const everyOption = (pages: Row[], sel: Selection, keys: Key[] = columns.map((c) => c.key)): Options =>
  Object.fromEntries(keys.map((key) => [key, options(pages, sel, key)]));

export function allState(values: string[], ticked: Set<string>): "all" | "some" | "none" {
  const n = values.filter((v) => ticked.has(v)).length;
  return n === 0 ? "none" : n === values.length ? "all" : "some";
}

// What a column's ticks ask for: everything ticked is no filter.
export const selected = (values: string[], ticked: Set<string>) =>
  allState(values, ticked) === "all" ? [] : values.filter((v) => ticked.has(v));

export function href(path: string, q: string, sel: Selection): string {
  const params = new URLSearchParams(q ? [["q", q]] : []);
  for (const { key } of columns) for (const v of sel[key]) params.append(key, v);
  return params.size ? `${path}?${params}` : path;
}

export const describe = (key: Key, values: string[]) =>
  `${columns.find((c) => c.key === key)!.label}: ${values.map((v) => name(key, v)).join(", ")}`;
