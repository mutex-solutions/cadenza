/** The message when someone you always accept shares something with you. Loaded when the first copy arrives. */
import { arrivals, linkOpened, type RecentStore } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import type { Toaster } from "@cadenza/ui-web";
import type { SourceRegistry } from "../sources/registry.ts";

/** The source's name, or "" while this server is the only one. */
function nameOf({ sources, homeName }: ReturnType<SourceRegistry["getState"]>, id?: string): string {
  if (!sources.length) return "";
  return id ? (sources.find((s) => s.source.id === id)?.source.name ?? "") : homeName;
}

interface Shows {
  toaster: Toaster;
  recent: RecentStore;
  /** The other servers in the library, and which of them sent this: none for this server. */
  sources: Pick<SourceRegistry, "getState">;
  id?: string;
  /** Leaves for the copy's own page, on the server that holds it. */
  go: (url: string) => void;
}

const heard = new WeakMap<Client, (e: ChangeEvent) => void>();

/** Hears of a copy that arrived on the server `client` talks to. */
export function arrived(client: Client, e: ChangeEvent, { toaster, recent, sources, id, go }: Shows): void {
  let hear = heard.get(client);
  if (!hear) {
    hear = arrivals(
      client,
      (a) => {
        const opened = a.link ? linkOpened(a.link, a.title) : null;
        const open = () => {
          if (!opened) return;
          recent.opened(opened);
          go(opened.url);
        };
        toaster.news(a.text, opened ? open : undefined);
      },
      () => nameOf(sources.getState(), id),
    );
    heard.set(client, hear);
  }
  hear(e);
}
