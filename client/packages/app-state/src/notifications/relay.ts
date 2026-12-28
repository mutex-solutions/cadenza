/**
 * The official phone apps' side of the push relay.
 * A server only ever holds a sealed handle, and a push carries no text when the owner shows nothing personal,
 * so the app then shows a fixed sentence for its kind.
 */
import { PlainError } from "@cadenza/app-transport";
import type { PushConfig } from "@cadenza/app-transport/api";

export type PhoneOS = "android" | "ios";

/** The only relay that can reach the official apps; the native token never goes anywhere else, whatever a server says. */
const OFFICIAL_RELAY = "https://push.mutex.solutions";

/** How long a sealed handle works; keep in sync with the relay's HANDLE_TTL_SECONDS (90 days). */
export const RELAY_HANDLE_TTL_MS = 90 * 24 * 60 * 60 * 1000;

/** Renew this long before a handle expires, so a phone never silently stops receiving. */
export const RELAY_HANDLE_RENEW_BEFORE_MS = 14 * 24 * 60 * 60 * 1000;

/** The request that seals this phone's native token at the relay for this server, or null when the server has no relay. */
export function relayHandleRequest(
  cfg: PushConfig,
  os: PhoneOS,
  nativeToken: string,
): { url: string; body: { platform: "apns" | "fcm"; token: string; server: string } } | null {
  if (!cfg.providers.includes("relay") || !cfg.relay_url || !cfg.relay_server) return null;
  if (cfg.relay_url.replace(/\/+$/, "") !== OFFICIAL_RELAY) return null;
  return {
    url: OFFICIAL_RELAY + "/v1/handles",
    body: { platform: os === "ios" ? "apns" : "fcm", token: nativeToken, server: cfg.relay_server },
  };
}

/** Where to check the official relay answers before offering push through it, or null when the server doesn't use it. */
export function relayProbeUrl(cfg: PushConfig): string | null {
  if (!cfg.providers.includes("relay") || !cfg.relay_url) return null;
  return cfg.relay_url.replace(/\/+$/, "") === OFFICIAL_RELAY ? OFFICIAL_RELAY + "/" : null;
}

/**
 * Who can read what a notification shows on its way to a phone, or "" when nobody can: only browsers are notified,
 * and their pushes are encrypted. When the server can't say how it sends (null), it is the official relay, as on most
 * servers; before it answers (undefined), nobody is named, as it could be the wrong one.
 */
export function titleCarriers(cfg: PushConfig | null | undefined): string {
  if (cfg === undefined) return "";
  if (!cfg) return "our relay and Apple or Google";
  if (cfg.providers.includes("relay")) return `${relayProbeUrl(cfg) ? "our" : "this server's"} relay and Apple or Google`;
  if (cfg.providers.includes("expo")) return "Expo and Apple or Google";
  return cfg.providers.includes("fcm") ? "Google" : "";
}

/** The relay's answer to the handle request, checked; what the app registers with the server as the "relay" token. */
export function relayDeviceToken(answer: unknown): { handle: string } {
  const handle = (answer as { handle?: unknown } | null)?.handle;
  if (typeof handle !== "string" || !handle) throw new PlainError("Couldn't turn on notifications for this phone. Try again later.");
  return { handle };
}

const WORDING: Record<string, { title: string; body: string }> = {
  question: { title: "An agent asks a question", body: "Open Cadenza to see it." },
  review: { title: "An agent posted work or wants your OK", body: "Open Cadenza to see it." },
  request: { title: "An agent wants to read, edit or publish something of yours", body: "Open the request to answer." },
  publish: { title: "An agent published something", body: "Open Cadenza to see it." },
  shared: { title: "Someone shared something with you", body: "Open Cadenza to see it." },
  takedown: { title: "A public page of yours was taken down", body: "Open the link to see why and to send a counter-notice." },
  device: { title: "New sign-in to your Cadenza account", body: "If this wasn't you, sign that device out in Settings." },
  summary: { title: "Notifications arrived during quiet hours", body: "Open Cadenza to see them." },
  test: { title: "Test notification from Cadenza", body: "Notifications are working." },
};

/** Shared originals carry a thread id; copies and old pushes open the shared list. */
export function sharedOriginal(id: unknown): boolean {
  return typeof id === "string" && /^t_[A-Za-z0-9_-]{1,62}$/.test(id);
}

/** What a relay push shows and opens. Unknown kinds still open Cadenza; an id only ever opens its artifact. */
export function relayNotification(data: unknown): { title: string; body: string; url: string; badge: number | null } {
  const d = (data ?? {}) as { kind?: unknown; id?: unknown; badge?: unknown; title?: unknown; body?: unknown };
  const kind = typeof d.kind === "string" ? d.kind : "";
  const id = typeof d.id === "string" && /^[A-Za-z0-9_-]{1,64}$/.test(d.id) ? d.id : "";
  // A request for a key is no artifact, whatever its id looks like.
  const url =
    kind === "key" ? "/" : kind === "device" ? "/settings" : kind === "shared" && !sharedOriginal(id) ? "/shared" : id ? `/a/${id}` : "/";
  // FCM data values are strings, APNs sends a number.
  const count = typeof d.badge === "string" && /^\d+$/.test(d.badge) ? Number(d.badge) : d.badge;
  const badge = typeof count === "number" && Number.isInteger(count) && count >= 0 ? count : null;
  // The owner's own title and body arrive unless notifications show nothing personal.
  if (typeof d.title === "string" && d.title && typeof d.body === "string" && d.body) return { title: d.title, body: d.body, url, badge };
  const { title, body } = WORDING[kind] ?? { title: "Cadenza", body: "Open Cadenza to see it." };
  return { title, body, url, badge };
}
