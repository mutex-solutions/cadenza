/**
 * Which Settings sections a person sees for one source (v0.2.7 filtered
 * Settings): only what this user, server and mode can use, so no section
 * shows up empty. Both apps read it.
 */
import type { Capabilities } from "../sources/capabilities.ts";

/** The sections Settings may show for one source. */
export interface VisibleSettings {
  /** Push on this device, and which kinds notify. */
  notifications: boolean;
  /** Local mode: the devices approved to use the server. */
  devices: boolean;
  /** Public mode: how you sign in (passkeys, email, password, SSO). */
  signIn: boolean;
  /** Public copies on share hosts. */
  publicCopies: boolean;
  /** One "Server admin" row that opens the web admin. */
  serverAdmin: boolean;
}

/**
 * visibleSettings decides the sections from the server's capabilities and
 * your role on it. Unknown capabilities (an older server) keep a section,
 * as it showed before.
 */
export function visibleSettings(caps: Capabilities, role: string | undefined): VisibleSettings {
  const publicMode = caps.mode === "public";
  return {
    notifications: caps.push !== false,
    devices: !publicMode,
    signIn: publicMode && (caps.signinMethods === null || caps.signinMethods.length > 0),
    publicCopies: caps.shareHosts !== false,
    serverAdmin: publicMode && (role === "owner" || role === "admin"),
  };
}

/** The web admin's address on a server: the web app is served from the API's own origin. */
export function serverAdminUrl(serverUrl: string): string {
  return `${new URL(serverUrl).origin}/admin`;
}
