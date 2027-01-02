import { cookies } from "next/headers";
import type { Kind } from "./app/(page)/review/assign";
import { redirect } from "next/navigation";

// The panel API is only reachable from this server process, never from the browser.
const API = process.env.HIVESTASH_PANEL_URL ?? "http://serve:8797";
export const COOKIE = "hivestash_session";

export type Page = {
  id: string; title: string; aliases?: string[]; type: string; domain: string; path: string; verification: string;
  sensitive: boolean; inbox: boolean; snippet?: string; text?: string;
  source?: string; author?: string; date?: string; version?: string;
  asset?: string; // missing if it has no valid one, and then only the owner sees it
};
// What the owner has to give an asset. A blocked one has to be repaired in its file first.
export type Unassigned = { kind: Kind; path: string; version: string; id: string; title: string; sensitive: boolean; reason?: string; blocked: boolean };
// What the page view needs to move an item. Wider: an agent that cannot see it now then will.
export type Movable = { kind: Kind; path: string; version: string; blocked: boolean; reason?: string; assets: { name: string; wider: boolean }[] };
export type WaitingSkill = { id: string; name: string; description: string; kind: "new" | "update" | "unapproved"; from?: string; proposed?: string };
export type SkillList = { waiting: WaitingSkill[]; skills: { name: string; description: string; date?: string; sensitive: boolean; asset?: string }[] };
export type SkillReview = WaitingSkill & {
  source?: string; works?: string; needs?: string; replaces?: string; note?: string; script: boolean; sensitive: boolean;
  asset?: string; // what the agent suggests
  changed: number; token: string;
  files: { path: string; status: "same" | "new" | "changed" | "deleted" | "will be deleted" | "will be replaced"; note?: string; lines: { op: " " | "+" | "-"; text: string; noeol?: boolean }[] }[];
};
export type Agent = { client: string; name: string; since: string; scopes: string[]; roles: string[] | null; assets: string[] | null; key: boolean; used?: string; token?: string };

// Next hides the message of an error from the browser but passes its digest on, which is how
// app/error.tsx knows this one.
export const UNREACHABLE = "unreachable";

async function send(path: string, init: RequestInit) {
  try {
    return await fetch(API + path, { ...init, cache: "no-store" });
  } catch (cause) {
    throw Object.assign(new Error("cannot reach the panel API", { cause }), { digest: UNREACHABLE });
  }
}

export async function api<T>(path: string, body?: unknown): Promise<T | null> {
  const session = (await cookies()).get(COOKIE)?.value;
  if (!session) redirect("/login");
  const res = await send(path, {
    method: body === undefined ? "GET" : "POST",
    headers: { Authorization: `Bearer ${session}` },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (res.status === 401) redirect("/login");
  if (res.status === 404) return null;
  if (!res.ok) {
    // A refusal can come with a reason for the owner to read.
    const why = res.status === 422 ? (await res.json().catch(() => null))?.error : undefined;
    throw Object.assign(new Error(`panel API ${res.status}`), { why });
  }
  return (await res.json()) as T;
}

export async function signIn(entered: string): Promise<{ session?: string; status: number }> {
  const res = await send("/login", { method: "POST", body: JSON.stringify({ password: entered }) });
  if (!res.ok) return { status: res.status };
  const { session } = await res.json();
  return { status: res.status, session };
}

// The assets of the config, general first.
export async function listAssets() {
  return (await api<{ assets: string[] }>("/assets"))?.assets ?? [];
}

// One kind of document, listed or searched.
export async function listDocuments(kind: "raw" | "wiki", q: string) {
  return (await api<Page[]>(`/pages?${new URLSearchParams({ kind, q })}`)) ?? [];
}
