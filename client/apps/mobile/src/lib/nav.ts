import { sourceId } from "@cadenza/app-state";

/** The app's screens. An artifact is named by its source (ADR-0022) and id. */
export type Screen =
  | { name: "library" }
  | { name: "artifact"; source: string; id: string }
  | { name: "settings" }
  | { name: "sources" }
  /** One source's own settings: its clients, sharing, access, notifications and server. */
  | { name: "source-settings"; source: string }
  /** trusted: chosen in the app (a known source, the hosted one); a link's address is not. */
  | { name: "add-source"; url?: string; trusted?: boolean }
  | { name: "welcome" }
  /** A canvas on one source: new, a draft of a new one, or a new version of a published one. */
  | { name: "canvas"; source: string; id?: string; draft?: string };

export type NavAction =
  { type: "push"; screen: Screen } | { type: "pop" } | { type: "reset"; screen: Screen } | { type: "open"; source: string; id: string };

/** A tiny screen stack. The bottom screen is never popped. */
export function navReducer(stack: Screen[], a: NavAction): Screen[] {
  switch (a.type) {
    case "push":
      return [...stack, a.screen];
    case "pop":
      return stack.length > 1 ? stack.slice(0, -1) : stack;
    case "reset":
      return [a.screen];
    case "open": {
      // From a notification or a link: the library underneath, the artifact on top, no duplicates.
      const top = stack[stack.length - 1];
      if (top?.name === "artifact" && top.id === a.id && top.source === a.source) return stack;
      return [{ name: "library" }, { name: "artifact", source: a.source, id: a.id }];
    }
  }
}

/** What a notification opens: an artifact id, Sharing with you, Settings, and its server when named. */
export interface NotificationTarget {
  id?: string;
  origin?: string;
  /** The server's relay id when a relay push names its server without a URL. */
  server?: string;
  shared?: boolean;
  settings?: boolean;
}

const ID = /^[A-Za-z0-9_-]{1,128}$/;

/**
 * Finds what a notification points at: data.url ("/a/<id>", or v0.1's
 * "/t/<id>", on its server), data.thread_id, or the push relay's kind and
 * id. A shared-with-you notification opens Shared with you, a sign-in opens
 * Settings, and neither ever opens an artifact; notifications only ever open
 * things (ADR-0016).
 */
export function notificationTarget(data: unknown): NotificationTarget | null {
  if (typeof data !== "object" || data === null) return null;
  const d = data as Record<string, unknown>;
  const named = typeof d.server === "string" ? d.server : undefined;
  let origin = named && /^https?:\/\/[^/]+$/.test(named) ? named : undefined;
  const server = named && !origin && ID.test(named) ? named : undefined;
  const withServer = <T extends object>(t: T): T => (server ? { ...t, server } : t);
  if (d.kind === "shared" || d.url === "/shared") return withServer(origin ? { shared: true, origin } : { shared: true });
  if (d.kind === "device" || d.url === "/settings") return withServer(origin ? { settings: true, origin } : { settings: true });
  let id: string | undefined;
  if (typeof d.url === "string") {
    const m = /^(https?:\/\/[^/]+)?\/[at]\/([^/?#]+)/.exec(d.url);
    if (m?.[2] !== undefined) {
      id = decodeURIComponent(m[2]);
      origin ??= m[1];
    }
  }
  if (!id && typeof d.thread_id === "string") id = d.thread_id;
  if (!id && typeof d.id === "string") id = d.id; // a push relay's signal: kind, id, badge
  if (!id || !ID.test(id)) return null;
  return withServer(origin ? { id, origin } : { id });
}

/**
 * Picks the source a notification opens: by its origin when it names one,
 * else by the relay server id recorded on a source's push route, else the
 * first source (a v0.1 push carried no server).
 */
export function sourceForNotification<T extends { id: string; url: string }>(
  sources: readonly T[],
  target: NotificationTarget,
  relayServers: ReadonlyMap<string, string>,
): T | undefined {
  if (target.origin) {
    // By source id, so the hosted service matches on its web or its API host.
    const id = sourceId(target.origin);
    return sources.find((s) => sourceId(s.url) === id);
  }
  if (target.server) return sources.find((s) => relayServers.get(s.id) === target.server);
  return sources[0];
}
