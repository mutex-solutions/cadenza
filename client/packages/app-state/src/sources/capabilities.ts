/**
 * What a server can do, read from /api/v1/version (v0.2.7): open sign-up,
 * sign-in methods, push, share hosts and Add a source on its web app. An
 * older server leaves the fields out; each reads as the v0.2.6 behaviour.
 */

/** A server's capabilities, as the apps decide what to show. */
export interface Capabilities {
  mode: "local" | "public";
  /** "open": anyone can create an account; "invite": only invited people. */
  signup: "open" | "invite";
  /** Sign-in methods the server offers: a subset of passkey, email, password, sso. Unknown on older servers. */
  signinMethods: string[] | null;
  /** The server can send push notifications to the phone apps. Unknown (null) on older servers. */
  push: boolean | null;
  /** Public copies go to share hosts: the hosts the server names, or true when it only says it can. Unknown (null) on older servers. */
  shareHosts: boolean | null;
  webSources: boolean;
  /** The operator turned Cadenza Hosted off (CADENZA_HOSTED=off): never offer or mention it. */
  hostedOff: boolean;
  /** The terms version sign-up must accept, when open sign-up has terms. */
  termsVersion: string;
  termsUrl: string;
}

const METHODS = new Set(["passkey", "email", "password", "sso"]);

const str = (v: unknown): string => (typeof v === "string" ? v : "");
const bool = (v: unknown): boolean | null => (typeof v === "boolean" ? v : null);

/** push is `{web, apps}` since v0.2.7 (#212); a bare boolean before. The phone needs apps. */
function pushOf(v: unknown): boolean | null {
  if (typeof v === "object" && v !== null && "apps" in v) return bool((v as { apps: unknown }).apps);
  return bool(v);
}

/** share_hosts lists the hosts since v0.2.7 (#212); a list means the server publishes copies (you can add your own hosts). */
function shareHostsOf(v: unknown): boolean | null {
  return Array.isArray(v) ? true : bool(v);
}

/** capabilitiesOf reads /api/v1/version's answer, whatever its age. */
export function capabilitiesOf(version: unknown): Capabilities {
  const v = (typeof version === "object" && version !== null ? version : {}) as Record<string, unknown>;
  const legal = (typeof v.legal === "object" && v.legal !== null ? v.legal : {}) as Record<string, unknown>;
  const methods = Array.isArray(v.signin_methods)
    ? v.signin_methods.filter((m): m is string => typeof m === "string" && METHODS.has(m))
    : null;
  const signup = v.signup === "open" ? "open" : "invite";
  return {
    mode: v.mode === "public" ? "public" : "local",
    signup,
    signinMethods: methods,
    push: pushOf(v.push),
    shareHosts: shareHostsOf(v.share_hosts),
    webSources: v.web_sources === true,
    hostedOff: v.hosted_off === true,
    termsVersion: signup === "open" ? str(legal.terms_version) : "",
    termsUrl: str(legal.terms_url),
  };
}

/** The sign-in screen's title: open sign-up says people can create an account too. */
export function signInTitle(caps: Pick<Capabilities, "signup">, host: string): string {
  return caps.signup === "open" ? "Sign in or create an account" : `Sign in to ${host}`;
}
