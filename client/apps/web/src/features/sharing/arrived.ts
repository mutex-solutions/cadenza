/** The message when someone you always accept shares something with you, or can open what you shared. Loaded with the first. */
import { arrivals, comingIn, linkOpened, pageFrom, type Arrival, type RecentStore } from "@cadenza/app-state";
import { errorLine, type Client } from "@cadenza/app-transport";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import type { Toaster } from "@cadenza/ui-web";
import { artifactPath } from "../../app/router.tsx";
import type { Sources } from "../sources/sources.ts";

/** The source's name, or "" while this server is the only one. */
function nameOf({ sources, homeName }: ReturnType<Sources["getState"]>, id?: string): string {
  if (!sources.length) return "";
  return id ? (sources.find((s) => s.source.id === id)?.source.name ?? "") : homeName;
}

interface Shows {
  toaster: Toaster;
  recent: RecentStore;
  /** The other servers in the library, and which of them sent this: none for this server. */
  sources: Pick<Sources, "getState">;
  id?: string;
  /** Leaves for the copy's own page, on the server that holds it, or for an artifact. */
  go: (url: string) => void;
}

const heard = new WeakMap<Client, (e: ChangeEvent) => void>();

/** Hears of what arrived, and of who came in to yours, on the server `client` talks to. */
export function arrived(client: Client, e: ChangeEvent, { toaster, recent, sources, id, go }: Shows): void {
  let hear = heard.get(client);
  if (!hear) {
    const pathOf = (artifact: string) => `${id ? `/sources/${encodeURIComponent(id)}` : ""}${artifactPath(artifact)}`;
    const show = (a: Arrival) => {
      const { artifact, mention, undo } = a;
      if (undo) {
        const back = () =>
          void undo().then(
            (done) => toaster.show(done),
            (e: unknown) => toaster.show(errorLine(e)),
          );
        return toaster.news(a.text, undefined, undefined, back);
      }
      if (artifact && mention) {
        const to = `${pathOf(artifact)}?person=${encodeURIComponent(mention.id)}`;
        return toaster.news(a.text, () => go(to), mention.action);
      }
      if (artifact) return toaster.news(a.text, () => go(pathOf(artifact)));
      const opened = a.link && pageFrom(client, a.link) ? linkOpened(a.link, a.title) : null;
      const open = () => {
        if (!opened) return;
        recent.opened(opened);
        go(opened.url);
      };
      toaster.news(a.text, opened ? open : undefined);
    };
    const source = () => nameOf(sources.getState(), id);
    // The page of that artifact shows who can open it: a message would only cover its Share, and Open is pointless there.
    const onScreen = (a: Arrival) => !!a.artifact && location.pathname === pathOf(a.artifact);
    const skip = (a: Arrival) => innerWidth <= 640 || innerHeight <= 480 || onScreen(a);
    const [came, joined] = [
      arrivals(client, (a) => (onScreen(a) ? undefined : show(a)), source),
      comingIn(client, (a) => (!a.mention && !a.undo && skip(a)) || show(a), source),
    ];
    hear = (event) => (event.kind === "sharing.changed" ? joined(event) : came(event));
    heard.set(client, hear);
  }
  hear(e);
}
