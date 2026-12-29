// Recently viewed on this phone, kept in the secure store, and the titles of links opened before their page was read.
import { isPrivateHost, RecentStore } from "@cadenza/app-state";
import { elsewhere, fileAddress, type Client } from "@cadenza/app-transport";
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

const ENTITIES: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', "#34": '"', "#39": "'" };

/**
 * A public page's title from its HTML (`<title>Release notes · Cadenza</title>`).
 * @internal Exported for its tests.
 */
export function pageTitle(html: string): string {
  const m = /<title>([^<]*?) · Cadenza<\/title>/.exec(html);
  return m?.[1] ? m[1].replace(/&(amp|lt|gt|quot|#34|#39);/g, (_, e: string) => ENTITIES[e] ?? "").trim() : "";
}

/** Whether a public page may be read at an address its link leads to: never on this phone, nor in the network around it when the link isn't. */
const readable = (at: string, link: URL) => elsewhere(at) && (isPrivateHost(link.hostname) || !isPrivateHost(new URL(at).hostname));

/**
 * The title of a public or shared link the in-app browser opened: from a signed-in source on the link's host, which
 * says it only to who may read it, else from a public page itself. "" when neither tells. read: the start of a page.
 */
export async function linkTitle(
  url: string,
  o: { clientFor: (host: string) => Client | undefined; fetch: typeof fetch; read: (url: string) => Promise<string> },
): Promise<string> {
  try {
    const u = new URL(url);
    const client = o.clientFor(u.host);
    if (client) {
      const r = await client.call("link-resolve", { query: { url } });
      if (r.title) return r.title;
    }
    // A /s/ page needs its reader's browser sign-in, which the app doesn't share.
    if (!u.pathname.startsWith("/p/")) return "";
    const at = await fileAddress(url, (next) => readable(next, u), o.fetch);
    return at ? pageTitle(await o.read(at)) : "";
  } catch {
    return "";
  }
}
