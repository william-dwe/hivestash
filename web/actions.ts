"use server";

// Next checks the Origin of every server action, which stops cross-site posts.
import { cookies } from "next/headers";
import { revalidatePath } from "next/cache";
import { redirect, unstable_rethrow } from "next/navigation";
import { api, signIn, COOKIE, UNREACHABLE } from "./lib";

export async function login(form: FormData) {
  const { session, status } = await signIn(String(form.get("password") ?? ""));
  if (!session) redirect(`/login?error=${status === 429 ? "locked" : "wrong"}`);
  (await cookies()).set(COOKIE, session, { httpOnly: true, secure: true, sameSite: "strict", path: "/", maxAge: 12 * 3600 });
  redirect("/");
}

export async function logout() {
  await api("/logout", {});
  (await cookies()).delete(COOKIE);
  redirect("/login");
}

export async function revoke(form: FormData) {
  await api("/revoke", { client: String(form.get("client") ?? "") });
  revalidatePath("/keys");
}

// The dropdown's value is a permission, with "+sensitive" when sensitive notes are included.
function chosen(value: string) {
  const [permission, extra] = value.split("+");
  return { permission, sensitive: extra === "sensitive" };
}

export async function createKey(name: string, permission: string): Promise<{ key?: string; error?: string }> {
  try {
    const res = await api<{ key: string }>("/keys", { name: String(name).trim(), ...chosen(String(permission)) });
    revalidatePath("/keys");
    return { key: res?.key };
  } catch (e) {
    unstable_rethrow(e); // a redirect to sign-in must still happen
    if ((e as { digest?: string }).digest === UNREACHABLE) return { error: "Cannot reach Hivestash. Try again in a moment." };
    return { error: "The key was not created. The name may be too long (60 characters, fewer with accents), or there are 100 keys already." };
  }
}

export async function setPermission(form: FormData) {
  await api("/permission", {
    client: String(form.get("client") ?? ""), ...chosen(String(form.get("permission") ?? "")),
  });
  revalidatePath("/keys");
}

export async function verify(form: FormData) {
  const id = String(form.get("id") ?? "");
  let failed = "";
  try {
    await api("/verify", { id, version: String(form.get("version") ?? ""), verified: form.get("verified") === "true" });
  } catch (e) {
    unstable_rethrow(e);
    failed = String(e).includes("409") ? "changed" : "failed";
  }
  redirect(`/document?${new URLSearchParams({ id, ...(failed && { error: failed }) })}`);
}

// A decision on a skill. The token stands for what the popup showed, so that nothing else is approved.
async function decide(route: "approve" | "reject" | "remove", body: object) {
  let failed = "";
  try {
    if ((await api(`/skill/${route}`, body)) === null) failed = "changed";
  } catch (e) {
    unstable_rethrow(e);
    const status = /panel API (\d+)/.exec(String(e))?.[1];
    // 502 is a decision that got half way.
    failed = status === "423" ? (route === "remove" ? "keptremove" : "kept") : status === "409" ? "changed" : status === "502" ? (route === "remove" ? "notdeleted" : "notrecorded") : "failed";
  }
  redirect(failed ? `/kb/skills?error=${failed}` : "/kb/skills");
}

const shown = (form: FormData) => ({ id: String(form.get("id") ?? ""), token: String(form.get("token") ?? "") });

export async function approveSkill(form: FormData) {
  await decide("approve", { ...shown(form), sensitive: form.get("sensitive") === "on" });
}

export async function rejectSkill(form: FormData) {
  await decide("reject", shown(form));
}

export async function removeSkill(form: FormData) {
  await decide("remove", { name: String(form.get("name") ?? "") });
}
