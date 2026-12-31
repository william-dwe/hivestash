import { cookies } from "next/headers";
import { redirect } from "next/navigation";

// The panel API is only reachable from this server process, never from the browser.
const API = process.env.HIVESTASH_PANEL_URL ?? "http://serve:8797";
export const COOKIE = "hivestash_session";

export type Page = {
  id: string; title: string; type: string; domain: string; path: string; verification: string;
  sensitive: boolean; inbox: boolean; snippet?: string; text?: string;
  source?: string; author?: string; date?: string; version?: string;
};
export type Agent = { client: string; name: string; since: string; scopes: string[]; key: boolean; used?: string; token?: string };

export async function api<T>(path: string, body?: unknown): Promise<T | null> {
  const session = (await cookies()).get(COOKIE)?.value;
  if (!session) redirect("/login");
  const res = await fetch(API + path, {
    method: body === undefined ? "GET" : "POST",
    headers: { Authorization: `Bearer ${session}` },
    body: body === undefined ? undefined : JSON.stringify(body),
    cache: "no-store",
  });
  if (res.status === 401) redirect("/login");
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`panel API ${res.status}`);
  return (await res.json()) as T;
}

export async function signIn(entered: string): Promise<{ session?: string; status: number }> {
  const res = await fetch(API + "/login", { method: "POST", body: JSON.stringify({ password: entered }), cache: "no-store" });
  if (!res.ok) return { status: res.status };
  const { session } = await res.json();
  return { status: res.status, session };
}

// One kind of document, listed or searched.
export async function listDocuments(kind: "raw" | "wiki" | "skill", q: string) {
  return (await api<Page[]>(`/pages?${new URLSearchParams({ kind, q })}`)) ?? [];
}
