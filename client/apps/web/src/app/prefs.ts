import { useSyncExternalStore } from "react";
import { read, write } from "./kept.ts";
import { followSetting } from "./otherTabs.ts";

/** Small settings kept on this device; each re-renders its readers when it changes. */
export interface Pref<T> {
  key: string;
  get(): T;
  set(v: T): void;
  use(): T;
  /** Reads it again, for one another tab may have changed. */
  reload(): void;
  /** Calls f after each change; returns a function that stops it. */
  subscribe(f: () => void): () => void;
}

/** One setting. Those used here load with the app; one only a lazy screen uses belongs beside that screen. */
export function makePref<T extends string | boolean>(
  key: string,
  fallback: T,
  valid: (raw: string) => boolean,
  tabs: "auto" | "manual" = "auto",
): Pref<T> {
  const parse = (raw: string | null): T => {
    if (raw === null || !valid(raw)) return fallback;
    return (typeof fallback === "boolean" ? raw === "1" : raw) as T;
  };
  let value = parse(read(key));
  const listeners = new Set<() => void>();
  const subscribe = (f: () => void) => {
    listeners.add(f);
    return () => {
      listeners.delete(f);
    };
  };
  const reload = () => {
    const next = parse(read(key));
    if (next === value) return;
    value = next;
    for (const f of listeners) f();
  };
  if (tabs === "auto") followSetting(key, reload);
  return {
    key,
    get: () => value,
    reload,
    set(v) {
      value = v;
      write(key, typeof v === "boolean" ? (v ? "1" : "0") : v);
      for (const f of listeners) f();
    },
    use: () => useSyncExternalStore(subscribe, () => value),
    subscribe,
  };
}

const bool = (raw: string) => raw === "1" || raw === "0";

/** The sidebar beside an artifact: on by default on the web. */
export const sidebarPref = makePref<boolean>("cadenza.sidebar", true, bool);

/** Single-key shortcuts (WCAG 2.1.4); Settings → Keyboard turns them off. */
export const singleKeysPref = makePref<boolean>("cadenza.keys.single", true, bool);

/** This browser's id among Settings → Devices' approved devices, kept when it was approved (Local mode). */
export const trustedDevicePref = makePref<string>("cadenza.trusted-device", "", () => true);

/** This browser's own id for asking to connect, made once (ConnectBrowser): asking again replaces the request it made before. */
export const installPref = makePref<string>("cadenza.install", "", () => true);

/** This browser has signed in with, or added, a passkey: its sign-in page leads with the passkey. */
export const passkeyUsedPref = makePref<boolean>("cadenza.passkey-used", false, bool);

/** The welcome was seen (or put off); Settings → Sources can show it again. */
export const welcomePref = makePref<"new" | "done" | "again">("cadenza.welcome", "new", (r) => ["new", "done", "again"].includes(r));

/** The library menu named the server's daily update check here (LibraryMenu): it does so once. */
export const updateCheckToldPref = makePref<boolean>("cadenza.update-check-told", false, bool);

/** Library groups and sources you folded (useFolded.ts writes it); they stay folded after a reload. */
export const foldedPref = makePref<string>("cadenza.folded", "", () => true);

/** Where Share made or copied a link last on this browser: "private", or the address a public link lives at. */
export const shareDestPref = makePref<string>("cadenza.share.last", "", () => true);

/** The tab Share opens on: Share or Send a copy, whichever was used last on this browser; "" when neither was. Never Publish. */
export const shareTabPref = makePref<"" | "share" | "copy">("cadenza.share.tab", "", (r) => ["share", "copy"].includes(r));

/** A new public page starts kept up to date (Settings → Sharing). */
export const syncNewCopiesPref = makePref<boolean>("cadenza.sync.new-copies", false, bool);

/** Settings → Text size: small, default or large; everything in rem scales with it. */
export const textSizePref = makePref<"s" | "m" | "l">("cadenza.text-size", "m", (r) => ["s", "m", "l"].includes(r));

/** Puts the text size on <html> (data-text-size), where app.css sets the root font size. */
export function applyTextSize(size = textSizePref.get(), root: HTMLElement = document.documentElement): void {
  if (size === "m") delete root.dataset.textSize;
  else root.dataset.textSize = size;
}

textSizePref.subscribe(() => applyTextSize());

/** Group by: by date for who never chose, and for who chose None, which it took the place of. */
export const groupByPref = makePref<"date" | "client" | "author">("cadenza.groupBy", "date", (r) =>
  ["date", "client", "author"].includes(r),
);
