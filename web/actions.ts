"use server";

// Next checks the Origin of every server action, which stops cross-site posts.
import { cookies } from "next/headers";
import { revalidatePath } from "next/cache";
import { redirect, unstable_rethrow } from "next/navigation";
import { api, signIn, COOKIE } from "./lib";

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

export type Made = { key?: string; name?: string; error?: string };

export async function createKey(_: Made, form: FormData): Promise<Made> {
  const name = String(form.get("name") ?? "").trim();
  try {
    const res = await api<{ key: string }>("/keys", {
      name, permission: String(form.get("permission") ?? ""), sensitive: form.get("sensitive") === "on",
    });
    revalidatePath("/keys");
    return { key: res?.key, name };
  } catch (e) {
    unstable_rethrow(e); // a redirect to sign-in must still happen
    return { error: "The key was not created. Give a name of up to 60 characters." };
  }
}

export async function setPermission(form: FormData) {
  await api("/permission", {
    client: String(form.get("client") ?? ""), permission: String(form.get("permission") ?? ""),
    sensitive: form.get("sensitive") === "on",
  });
  revalidatePath("/keys");
}
