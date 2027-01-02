"use server";

// Next checks the Origin of every server action, which stops cross-site posts.
import { cookies } from "next/headers";
import { revalidatePath } from "next/cache";
import { redirect, unstable_rethrow } from "next/navigation";
import { problemFor, type Outcome, type Verb } from "./app/(page)/kb/skills/decision";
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
const shown = (form: FormData) => ({ id: String(form.get("id") ?? ""), token: String(form.get("token") ?? "") });
const bodies = {
  approve: (form: FormData) => ({ ...shown(form), sensitive: form.get("sensitive") === "on" }),
  reject: shown,
  remove: (form: FormData) => ({ name: String(form.get("name") ?? "") }),
};

// Says what came of it and changes nothing on the page, so that the popup is still there to show it.
export async function decideSkill(verb: Verb, form: FormData): Promise<Outcome> {
  if (!Object.hasOwn(bodies, verb)) return { ok: false, problem: "failed" }; // anybody signed in can call this
  try {
    if ((await api(`/skill/${verb}`, bodies[verb](form))) !== null) return { ok: true };
    return { ok: false, problem: problemFor(verb, null) };
  } catch (e) {
    unstable_rethrow(e);
    return { ok: false, problem: problemFor(verb, /panel API (\d+)/.exec(String(e))?.[1]) };
  }
}

// The same for a form posted without JavaScript, which can only be told through the address.
async function decide(verb: Verb, form: FormData) {
  const outcome = await decideSkill(verb, form);
  redirect(outcome.ok ? "/kb/skills" : `/kb/skills?error=${outcome.problem}`);
}

export async function approveSkill(form: FormData) {
  await decide("approve", form);
}

export async function rejectSkill(form: FormData) {
  await decide("reject", form);
}

export async function removeSkill(form: FormData) {
  await decide("remove", form);
}
