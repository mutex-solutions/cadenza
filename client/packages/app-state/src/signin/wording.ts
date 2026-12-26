import type { SecurityEntry, SigninDevice, SigninMethods } from "@cadenza/app-transport/api";
import { timeAgo } from "../format.ts";

/**
 * How someone signed in, as a phrase after "Signed in with".
 * @internal Exported for its tests.
 */
export function methodPhrase(method: string | undefined, ssoName = "company SSO"): string {
  switch (method) {
    case "invite":
      return "an invite link";
    case "passkey":
      return "a passkey";
    case "email":
      return "an email code or link";
    case "sso":
      return ssoName;
    case "password":
      return "a password";
    case "recovery":
      return "a recovery code";
    case "app":
      return "the app";
    case "code":
      return "a code from a signed-in device";
    default:
      return method || "an unknown method";
  }
}

/** The log's detail for what `cadenza-server owner remove-passkeys` did. */
const ON_COMMAND_LINE = "on the server's command line";

/** One security-log line in plain words. */
export function securityEntryText(e: SecurityEntry, ssoName?: string): string {
  switch (e.kind) {
    case "signin":
      // A device approved by code: the log's detail names the device that approved it.
      if (e.method === "code" && e.detail) return `Signed in, ${e.detail}`;
      return `Signed in with ${methodPhrase(e.method, ssoName)}`;
    case "signin_failed":
      return e.method ? `Failed sign-in with ${methodPhrase(e.method, ssoName)}` : "Failed sign-in";
    case "signout":
      return "Signed out";
    case "password_reset":
      return "Owner password reset. All devices and agents signed out.";
    case "device_ended":
      if (e.detail === ON_COMMAND_LINE) return `Signed out everywhere, ${e.detail}`;
      return e.detail === "everywhere else" ? "Signed out everywhere else" : "Signed out a device";
    case "passkey_added":
      return e.detail ? `Passkey added: ${e.detail}` : "Passkey added";
    case "passkey_removed":
      return e.detail ? `Passkey removed, ${e.detail}` : "Passkey removed";
    case "recovery_codes_new":
      return "New recovery codes";
    case "recovery_code_used":
      return "Recovery code used";
    case "settings_changed":
      return e.detail ? `Sign-in settings changed: ${e.detail}` : "Sign-in settings changed";
    case "token_reuse":
      return "Sign-in used twice: the device was signed out";
    case "email_code_sent":
      return "Sign-in code emailed";
    case "email_code_locked":
      return "Sign-in code locked after too many wrong tries";
    case "email_changed":
      return e.detail ? `Sign-in email changed to ${e.detail}` : "Sign-in email changed";
    case "handle_removed":
      return `An admin took ${e.detail || "your @name"} away`;
    default:
      return e.kind;
  }
}

/** The small line under a security-log entry: device and address. */
export function securityEntryDetail(e: SecurityEntry): string {
  return [e.device, e.where].filter(Boolean).join(" · ");
}

function ago(at: number, now: number): string {
  const when = timeAgo(at, now);
  // Past a week it is a date, which reads on its own.
  return when === "now" || /^\d{4}-/.test(when) ? when : `${when} ago`;
}

/**
 * The line under a signed-in device: where and when it was last used. Given the whole list, devices with one name
 * also say when each signed in, so they can be told apart.
 */
export function deviceSubtitle(d: SigninDevice, now: number = Date.now(), all: readonly SigninDevice[] = []): string {
  const app = d.kind === "app" ? "Cadenza app" : "";
  // Approved by code rather than signed in on: an extra one stands out.
  const byCode = d.approved_by ? `approved by code on ${d.approved_by}` : "";
  const twin = all.some((o) => o.id !== d.id && o.name === d.name);
  const used = twin ? [`signed in ${ago(d.created_at, now)}`, `last used ${ago(d.last_used_at, now)}`] : [ago(d.last_used_at, now)];
  return [app, byCode, d.where, ...used].filter(Boolean).join(" · ");
}

/** Whether text looks like an email address worth sending a link to. */
export function looksLikeEmail(text: string): boolean {
  return /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(text.trim());
}

/** Why an SSO issuer can't be saved, or undefined when it can. */
export function issuerProblem(issuer: string): string | undefined {
  if (!issuer.trim()) return "The issuer URL is required";
  return /^https:\/\/[^/\s]+/.test(issuer.trim()) ? undefined : "The issuer must be an https address";
}

/** Splits "acme.dev, @example.com" into domains. */
export function parseDomains(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((d) => d.trim().replace(/^@/, "").toLowerCase())
    .filter(Boolean);
}

/** Which sign-in buttons to show, in the page's order. */
export function signinButtons(m: SigninMethods): { passkey: boolean; sso?: string; email: boolean; password: boolean } {
  if (m.sso && m.sso_only) return { passkey: false, sso: m.sso.name, email: false, password: false };
  return { passkey: m.passkey, sso: m.sso?.name, email: m.email_link, password: m.password };
}

/** The token in an email link's fragment ("#token=…"), or undefined. */
export function linkToken(hash: string): string | undefined {
  const t = new URLSearchParams(hash.replace(/^#/, "")).get("token");
  return t || undefined;
}
