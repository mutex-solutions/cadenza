/**
 * What adding a source also asked for, in the same step: sync this browser's settings through it, and publish this
 * server's public links there. The choice waits in this tab while the source's sign-in runs; nothing secret is kept.
 */
import { connectSources } from "@cadenza/app-state";
import { type TokenShelf } from "@cadenza/app-state/web";
import type { Client } from "@cadenza/app-transport";
import { browserShelf } from "./browser.ts";

export interface Also {
  sync: boolean;
  publish: boolean;
}

const KEY = "cadenza.source-also";
const NONE: Also = { sync: false, publish: false };

/** rememberAlso keeps the choice for one source until its sign-in comes back. */
export function rememberAlso(id: string, also: Also, tab: TokenShelf = browserShelf("sessionStorage")): void {
  try {
    if (also.sync || also.publish) tab.setItem(KEY, JSON.stringify({ id, sync: also.sync, publish: also.publish }));
    else tab.removeItem(KEY);
  } catch {
    /* storage blocked: the source is added without the extras */
  }
}

/** takeAlso reads the choice for the source that just signed in, using it up. */
export function takeAlso(id: string, tab: TokenShelf = browserShelf("sessionStorage")): Also {
  try {
    const v = JSON.parse(tab.getItem(KEY) ?? "null") as (Partial<Also> & { id?: unknown }) | null;
    tab.removeItem(KEY);
    return v?.id === id ? { sync: v.sync === true, publish: v.publish === true } : NONE;
  } catch {
    return NONE;
  }
}

/** What the sign-in callback needs to finish the extras. */
export interface AlsoDeps {
  /** This server. */
  home: Client;
  /** The source that just signed in. */
  source: { name: string; url: string; client: Client };
  say: (message: string) => void;
  /** Turns settings sync on through the source. */
  syncThrough: (url: string) => void;
}

/** applyAlso does what was asked once the source is signed in, and answers where to go next. */
export async function applyAlso(also: Also, d: AlsoDeps): Promise<string> {
  if (also.publish) {
    try {
      await connectSources(d.home, d.source.client, d.source.url);
      d.say(`Public links can now be published on ${d.source.name}`);
    } catch {
      d.say(`Couldn't set up public links on ${d.source.name}. Connect it under Settings → Sharing.`);
    }
  }
  if (!also.sync) return "/";
  d.syncThrough(d.source.url);
  return "/settings/sync";
}
