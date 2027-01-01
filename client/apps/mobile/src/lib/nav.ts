import { sharedOriginal, sourceId, type AddressPlace, type PagePlace } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";

/** The pages of one source's settings. */
export type SourcePage = "account" | "access" | "devices" | "sharing" | "server";

/** The app's screens. An artifact is named by its source and id. */
export type Screen =
  | { name: "library" }
  /** at: the version and page its link names. version: the one it opens with, by its number. */
  | { name: "artifact"; source: string; id: string; at?: AddressPlace; version?: number }
  /** A copy someone sent you on one source, by the slug of its /s/ link. */
  | { name: "shared-copy"; source: string; slug: string; place?: PagePlace }
  /** A link to somebody's artifact, on a source you are signed in to: who shares it, and Accept. */
  | { name: "share-door"; source: string; origin: string; token: string }
  /** at: how far down it was when one of its rows led on, for Back. */
  | { name: "settings"; at?: number }
  | { name: "licences" }
  /** A page of this phone's settings. */
  | { name: "setting"; page: "appearance" | "notes" | "sync" | "about" }
  /** Notifications on this phone, from every server. */
  | { name: "notifications" }
  /** One source: its name, its settings, and the ways to leave it. */
  | { name: "source-settings"; source: string }
  | { name: "source-setting"; source: string; page: SourcePage }
  /**
   * Keys for agents on one source that offers them. client: that of the sign-in it was opened with; it closes when
   * another takes its place. machine: at this computer. request: the one a notification is about.
   */
  | { name: "agent-keys"; source: string; client: object; machine?: string; request?: string }
  /**
   * trusted: chosen in the app (a known source, the hosted one); a link's address is not. toOpen: on the way to
   * something a link names, so signing in asks nothing else. link: that link, which opens once you are signed in there.
   */
  | { name: "add-source"; url?: string; trusted?: boolean; toOpen?: boolean; link?: string }
  /** The @name made for a new account, once after signing in. people: what the source said of it. */
  | { name: "your-name"; source: string; people: PeopleSettings; owner: boolean }
  | { name: "welcome" }
  /**
   * A canvas on one source: new, a draft of a new one, or a published one. `source` is "phone" for a note that
   * lives on this phone only; `note` names a note's file on this phone. unsaved: the text the
   * draft's page kept on this phone is opened again.
   */
  | { name: "canvas"; source: string; id?: string; draft?: string; note?: string; unsaved?: true };

export type NavAction =
  | { type: "push"; screen: Screen }
  /** Puts a screen in the place of the one on top: Back goes where it went before. */
  | { type: "replace"; screen: Screen }
  /** Puts a screen on top, unless the person has gone into something by now: then it is not shown at all. */
  | { type: "offer"; screen: Screen }
  | { type: "pop" }
  | { type: "reset"; screen: Screen }
  /** A source is no longer on this phone: its screens go. */
  | { type: "gone"; source: string }
  | { type: "open"; source: string; id: string; at?: AddressPlace };

/** Whether a screen shows something of a source. */
export const isOf = (s: Screen, source: string): boolean => "source" in s && s.source === source;

const RESTING: readonly Screen["name"][] = [
  "library",
  "settings",
  "setting",
  "notifications",
  "source-settings",
  "source-setting",
  "licences",
];

/** A tiny screen stack. The bottom screen is never popped. */
export function navReducer(stack: Screen[], a: NavAction): Screen[] {
  switch (a.type) {
    case "push":
      return [...stack, a.screen];
    case "offer":
      return RESTING.includes(stack[stack.length - 1]?.name ?? "library") ? [...stack, a.screen] : stack;
    case "replace":
      return [...stack.slice(0, -1), a.screen];
    case "pop":
      return stack.length > 1 ? stack.slice(0, -1) : stack;
    case "reset":
      return [a.screen];
    case "gone": {
      const rest = stack.filter((s) => !isOf(s, a.source));
      if (rest.length === stack.length) return stack;
      return rest.length ? rest : [{ name: "library" }];
    }
    case "open": {
      // From a notification or a link: the library underneath, the artifact on top, no duplicates.
      const top = stack[stack.length - 1];
      const screen: Screen = { name: "artifact", source: a.source, id: a.id, ...(a.at ? { at: a.at } : {}) };
      // An earlier version asked for by number is not what a link to the artifact means.
      if (top?.name === "artifact" && top.id === a.id && top.source === a.source && !top.version)
        return a.at ? [...stack.slice(0, -1), screen] : stack;
      return [{ name: "library" }, screen];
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
  /** A request for a key, by its id. It never opens an artifact. */
  key?: string;
}

const ID = /^[A-Za-z0-9_-]{1,128}$/;

/**
 * Finds what a notification points at: data.url ("/a/<id>", or v0.1's "/t/<id>"), data.thread_id, or the push
 * relay's kind and id. Notifications only ever open things.
 */
export function notificationTarget(data: unknown): NotificationTarget | null {
  if (typeof data !== "object" || data === null) return null;
  const d = data as Record<string, unknown>;
  const named = typeof d.server === "string" ? d.server : undefined;
  let origin = named && /^https?:\/\/[^/]+$/.test(named) ? named : undefined;
  const server = named && !origin && ID.test(named) ? named : undefined;
  const withServer = <T extends object>(t: T): T => (server ? { ...t, server } : t);
  // First, whatever else it says: it opens that request or nothing.
  if (d.kind === "key") {
    if (typeof d.id !== "string" || !ID.test(d.id)) return null;
    return withServer(origin ? { key: d.id, origin } : { key: d.id });
  }
  if (d.kind === "device" || d.url === "/settings") return withServer(origin ? { settings: true, origin } : { settings: true });
  let id: string | undefined;
  if (typeof d.url === "string") {
    const m = /^(https?:\/\/[^/]+)?\/[at]\/([^/?#]+)/.exec(d.url);
    if (m?.[2] !== undefined) {
      try {
        id = decodeURIComponent(m[2]);
      } catch {
        return null; // no address of an artifact
      }
      origin ??= m[1];
    }
  }
  if (!id && typeof d.thread_id === "string") id = d.thread_id;
  if (!id && typeof d.id === "string") id = d.id; // a push relay's signal: kind, id, badge
  if ((d.kind === "shared" || d.url === "/shared") && !sharedOriginal(id))
    return withServer(origin ? { shared: true, origin } : { shared: true });
  if (!id || !ID.test(id)) return null;
  return withServer(origin ? { id, origin } : { id });
}

/**
 * Picks the source a notification opens: by its origin when it names one,
 * else by the relay server id recorded on a source's push route, else the
 * first source (a v0.1 push carried no server). A request for a key is never guessed at.
 * @internal Exported for its tests.
 */
export function sourceForNotification<T extends { id: string; url: string }>(
  sources: readonly T[],
  target: NotificationTarget,
  relayServers: ReadonlyMap<string, string>,
): T | undefined {
  if (target.origin) {
    // Its address now, else the one it was added at: a server that moved may still name that one.
    const id = sourceId(target.origin);
    return sources.find((s) => sourceId(s.url) === id) ?? sources.find((s) => s.id === id);
  }
  if (target.server) return sources.find((s) => relayServers.get(s.id) === target.server);
  return target.key ? undefined : sources[0];
}

/** What finding a relay push's source needs: the relay id this phone saved with a source, and asking the source for it. */
export interface RelayIds<T> {
  /** The source's saved push registration, or null when this phone gets no notifications from it. */
  saved: (source: T) => Promise<{ relayServer?: string } | null>;
  ask: (source: T) => Promise<string | undefined>;
  /** Ends when the asking has taken long enough: a source that has not answered by then is not waited for. */
  patience?: () => Promise<void>;
}

/**
 * Finds the source a tapped notification belongs to. A relay push names its server by relay id only: the ids
 * this phone saved are tried first, so a source that can't be reached never holds the tap up. Sources with none
 * saved are asked and the first match wins. With no match, the one source that sends this phone notifications
 * is it, unless its relay id is known to be another: a push from a server this phone doesn't have opens nothing.
 * A request for a key is only ever opened on the source that is known to have sent it.
 */
export async function findNotificationSource<T extends { id: string; url: string }>(
  sources: readonly T[],
  target: NotificationTarget,
  ids: RelayIds<T>,
): Promise<T | undefined> {
  const want = target.server;
  if (target.origin || !want) return sourceForNotification(sources, target, new Map());
  const saved = await Promise.all(sources.map((s) => ids.saved(s).catch(() => null)));
  const known = sources.find((_, i) => saved[i]?.relayServer === want);
  if (known) return known;
  const unknown = sources.filter((_, i) => !saved[i]?.relayServer);
  // The sources whose relay id is still not known: one that answers with another id is ruled out.
  const unsure = new Set(unknown);
  const asked = await new Promise<T | undefined>((resolve) => {
    let left = unknown.length;
    if (left === 0) resolve(undefined);
    void ids.patience?.().then(() => resolve(undefined));
    for (const s of unknown) {
      ids
        .ask(s)
        .catch(() => undefined)
        .then((id) => {
          left -= 1;
          if (id !== undefined && id !== want) unsure.delete(s);
          if (id === want) resolve(s);
          else if (left === 0) resolve(undefined);
        });
    }
  });
  if (asked || target.key) return asked;
  const registered = sources.filter((s, i) => saved[i] && unsure.has(s));
  if (registered.length === 1) return registered[0];
  return sources.length === 1 && unsure.size === 1 ? sources[0] : undefined;
}
