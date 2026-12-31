/** The rules and words behind the web's /admin area; admins see counts and sizes, never content. */
import type { Account, AccountQuotaInput, SigninSettings } from "@cadenza/app-transport/api";
import { megabytes } from "./accounts.ts";

/** One section of /admin: its path part, its menu label and the line under it. */
export interface AdminSection {
  key: "users" | "invites" | "signin" | "reports" | "log" | "server";
  label: string;
  hint: string;
}

const ALL: readonly AdminSection[] = [
  { key: "users", label: "Users", hint: "Roles, limits and account access" },
  { key: "invites", label: "Invites", hint: "Who is invited and hasn't joined yet" },
  { key: "signin", label: "Sign-up and sign-in", hint: "Who can join, and how people sign in" },
  { key: "reports", label: "Reports", hint: "Takedowns and reports on accounts" },
  { key: "log", label: "Security log", hint: "Admin actions and your sign-ins" },
  { key: "server", label: "Server", hint: "Mode, version and sign-up" },
];

/** The sections /admin shows; Local mode has no invites, as only your network reaches the server. */
export function adminSections(mode: string): AdminSection[] {
  if (mode === "public") return [...ALL];
  return ALL.filter((s) => s.key !== "invites");
}

/** The section a path part names, else null (an unknown /admin/x is not found). */
export function adminSection(mode: string, key: string): AdminSection | null {
  return adminSections(mode).find((s) => s.key === key) ?? null;
}

/** A user row in /admin. */
export type AdminUser = Account;

/** Disabled when the server says so, or suspended on an older server. */
export function isDisabled(u: Pick<AdminUser, "suspended" | "status">): boolean {
  return u.status === "disabled" || u.status === "suspended" || u.suspended;
}

/** Users whose name, @name, email or role holds every word of the query, in the order given. */
export function filterUsers<T extends Pick<AdminUser, "name" | "email" | "role" | "handle">>(users: readonly T[], query: string): T[] {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return [...users];
  return users.filter((u) => {
    const hay = `${u.name} ${u.handle ? `@${u.handle}` : ""} ${u.email} ${u.role}`.toLowerCase();
    return words.every((w) => hay.includes(w));
  });
}

const DAY = 24 * 60 * 60 * 1000;

/** A day for a user line: "today", "yesterday", "3 days ago", or "12 Mar 2026". */
export function dayLabel(ms: number, now = Date.now()): string {
  const days = Math.round((startOfDay(now) - startOfDay(ms)) / DAY);
  if (days <= 0) return "today";
  if (days === 1) return "yesterday";
  if (days < 7) return `${days} days ago`;
  return new Date(ms).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
}

function startOfDay(ms: number): number {
  const d = new Date(ms);
  d.setHours(0, 0, 0, 0);
  return d.getTime();
}

/** "Active today", "Active 3 days ago", or "Never signed in" (0 or missing). */
export function lastActiveLabel(ms: number | undefined, now = Date.now()): string {
  if (!ms) return "Never signed in";
  return `Active ${dayLabel(ms, now)}`;
}

/** Counts and storage, never content: "12 artifacts · 4.2 MB · 1 machine". */
export function usageLabel(u: Pick<AdminUser["usage"], "artifacts" | "bytes" | "machines">): string {
  const n = (k: number, one: string, many: string) => `${k} ${k === 1 ? one : many}`;
  return [n(u.artifacts, "artifact", "artifacts"), megabytes(u.bytes), n(u.machines, "CLI", "CLIs")].join(" · ");
}

/** The quota editor uses MB, but the server stores whole bytes. Never round an existing limit. */
export function accountQuota(artifacts: string, mb: string): AccountQuotaInput | null {
  const max_artifacts = Number(artifacts);
  const megs = Number(mb);
  // Dividing a byte count by 2^20 and multiplying back is exact, so rounding never changes a limit read from the server.
  const max_bytes = Number.isFinite(megs) ? Math.round(megs * 1024 * 1024) : NaN;
  if (!artifacts.trim() || !mb.trim() || megs < 0 || ![max_artifacts, max_bytes].every((n) => Number.isSafeInteger(n) && n >= 0))
    return null;
  return { max_artifacts, max_bytes };
}

/** A quota in words: "No limit" for 0. */
export function quotaLabel(n: number, kind: "artifacts" | "bytes"): string {
  if (!n) return "No limit";
  return kind === "bytes" ? megabytes(n) : `${n} ${n === 1 ? "artifact" : "artifacts"}`;
}

/** Company SSO can admit people even when open sign-up by email is off. */
export function signupLabel(signup: string | undefined, sso?: SigninSettings["sso"], methods?: readonly string[]): string {
  if (signup === "open") return "Open: anyone can create an account";
  if (sso?.on && !sso.only) return "Colleagues can join through company SSO without an invite. Others need an invite.";
  if (sso?.on || methods?.includes("sso")) return "New members join through company SSO without an invite";
  return "Invite only: people join from an invite";
}

/** Why open sign-up by email differs from CADENZA_SIGNUP, once the settings are here. */
export function signupReason(
  signup: string,
  set: string,
  settings: Pick<SigninSettings, "email_link" | "mail_ready" | "sso"> | undefined,
): string {
  if (set !== "open" || signup === "open") return "Set by CADENZA_SIGNUP on the server.";
  if (!settings) return "";
  const open = "CADENZA_SIGNUP is open on the server, but";
  if (settings.sso?.on && settings.sso.only) return `${open} SSO only is on.`;
  const needs = `${open} open sign-up needs an email code, and`;
  if (!settings.email_link) return `${needs} Email code is off.`;
  return settings.mail_ready ? "" : `${needs} the server can't send email.`;
}

const METHOD_NAMES: Record<string, string> = { passkey: "Passkeys", email: "Email code", password: "Password", sso: "Company SSO" };

/** The allowed sign-in methods in words: "Passkeys, Email code". */
export function methodsLabel(methods: readonly string[] | undefined): string {
  const names = (methods ?? []).map((m) => METHOD_NAMES[m] ?? m);
  return names.length ? names.join(", ") : "None";
}
