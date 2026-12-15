import type { SecurityEntry, SigninDevice, SigninMethods } from "@cadenza/app-transport/api";
import { timeAgo } from "../format.ts";

/**
 * How someone signed in, as a phrase after "Signed in with".
 * @internal Exported for its tests.
 */
export function methodPhrase(method: string | undefined, ssoName = "company SSO"): string {
  switch (method) {
    case "passkey":
      return "a passkey";
    case "email":
      return "an email link";
    case "sso":
      return ssoName;
    case "password":
      return "a password";
    case "recovery":
      return "a recovery code";
    case "app":
      return "the app";
    default:
      return method || "an unknown method";
  }
}

/** One security-log line in plain words. */
export function securityEntryText(e: SecurityEntry, ssoName?: string): string {
  switch (e.kind) {
    case "signin":
      return `Signed in with ${methodPhrase(e.method, ssoName)}`;
    case "signin_failed":
      return e.method ? `Failed sign-in with ${methodPhrase(e.method, ssoName)}` : "Failed sign-in";
    case "signout":
      return "Signed out";
    case "device_ended":
      return e.detail === "everywhere else" ? "Signed out everywhere else" : "Signed out a device";
    case "passkey_added":
      return e.detail ? `Passkey added: ${e.detail}` : "Passkey added";
    case "passkey_removed":
      return "Passkey removed";
    case "recovery_codes_new":
      return "New recovery codes";
    case "recovery_code_used":
      return "Recovery code used";
    case "settings_changed":
      return "Sign-in settings changed";
    case "token_reuse":
      return "Sign-in used twice: the device was signed out";
    case "email_changed":
      return e.detail ? `Sign-in email changed to ${e.detail}` : "Sign-in email changed";
    default:
      return e.kind;
  }
}

/** The small line under a security-log entry: device and address. */
export function securityEntryDetail(e: SecurityEntry): string {
  return [e.device, e.where].filter(Boolean).join(" · ");
}

/** The line under a signed-in device: where and when it was last used. */
export function deviceSubtitle(d: SigninDevice, now: number = Date.now()): string {
  const app = d.kind === "app" ? "Cadenza app" : "";
  const when = timeAgo(d.last_used_at, now);
  return [app, d.where, when === "now" ? "now" : `${when} ago`].filter(Boolean).join(" · ");
}

/** Whether text looks like an email address worth sending a link to. */
export function looksLikeEmail(text: string): boolean {
  return /^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(text.trim());
}

/** The answer to an email-link request: the same whether or not the account exists. */
export function emailLinkSent(email: string): string {
  return `If ${email.trim()} can sign in here, a link is on its way. Check your inbox.`;
}

/** Why an SSO issuer can't be saved, or undefined when it can. */
export function issuerProblem(issuer: string): string | undefined {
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

/** An app waiting for this sign-in: from ?app_challenge=…&app_redirect=… */
export function appRequest(search: string): { challenge: string; redirect: string } | undefined {
  const q = new URLSearchParams(search);
  const challenge = q.get("app_challenge");
  const redirect = q.get("app_redirect");
  return challenge && redirect ? { challenge, redirect } : undefined;
}
