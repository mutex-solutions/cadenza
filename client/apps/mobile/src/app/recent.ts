// Recently viewed on this phone, kept in the secure store, and the titles of links opened before their page was read.
import { RecentStore } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { SecureStoreLike } from "../lib/session";
import { STORE_KEYS } from "../lib/storeKeys";

/** The phone's Recently viewed, loading the saved list now. */
export function phoneRecent(store: SecureStoreLike): RecentStore {
  const recent = new RecentStore({
    shelf: { read: () => store.getItemAsync(STORE_KEYS.recent), write: (raw) => store.setItemAsync(STORE_KEYS.recent, raw) },
  });
  void recent.load();
  return recent;
}

/** Drops what was opened on a source removed from this phone: it can't open any more. */
export function forgetSource(recent: RecentStore, id: string): void {
  const { entries } = recent.getState();
  const left = entries.filter((e) => e.source !== id);
  if (left.length < entries.length) recent.restore(left);
}

const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', "#34": '"', "#39": "'" };

/**
 * A public page's title from its HTML (`<title>Release notes · Cadenza</title>`).
 * @internal Exported for its tests.
 */
export function pageTitle(html: string): string {
  const m = /<title>([^<]*?) · Cadenza<\/title>/.exec(html);
  return m?.[1] ? m[1].replace(/&(amp|lt|gt|quot|#34|#39);/g, (_, e: string) => ENTITIES[e] ?? "").trim() : "";
}

const TITLE_WAIT_MS = 8000;

/**
 * The title of a public or shared link the in-app browser opened: from a signed-in source on the link's host, which
 * says it only to who may read it, else from a public page itself. "" when neither tells.
 */
export async function linkTitle(url: string, o: { clientFor: (host: string) => Client | undefined; fetch: typeof fetch }): Promise<string> {
  try {
    const u = new URL(url);
    const client = o.clientFor(u.host);
    if (client) {
      const r = await client.call("link-resolve", { query: { url } });
      if (r.title) return r.title;
    }
    // A /s/ page needs its reader's browser sign-in, which the app doesn't share.
    if (!u.pathname.startsWith("/p/")) return "";
    const ctl = new AbortController();
    const timer = setTimeout(() => ctl.abort(), TITLE_WAIT_MS);
    try {
      const res = await o.fetch(url, { signal: ctl.signal, credentials: "omit" });
      return res.ok ? pageTitle(await res.text()) : "";
    } finally {
      clearTimeout(timer);
    }
  } catch {
    return "";
  }
}
