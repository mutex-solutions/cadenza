import { useCallback, useLayoutEffect, useState } from "react";
import * as WebBrowser from "expo-web-browser";
import { systemScreen } from "../native/systemScreen";
import { askServer, linkOpened, newestOnly, sharedKey } from "@cadenza/app-state";
import { routeLink } from "../features/links/route";
import { pageStart } from "../lib/pageStart";
import { linkTitle } from "./recent";
import { useShell } from "./shell";

/**
 * Opens a pasted or tapped link; message is what the Open a link sheet says when it can't. A copy sent to you opens in
 * the app and a public page in the in-app browser; both stay in Recently viewed, named once their title is known.
 */
export function useLinkOpener() {
  const { sources, nav, recent, beginLink } = useShell();
  const [ask] = useState(newestOnly);
  useLayoutEffect(() => () => void ask(), [ask]);
  const [message, setMessage] = useState("");
  const open = useCallback(
    (text: string): boolean => {
      const current = ask();
      const latest = beginLink?.();
      const opened = linkOpened(text);
      const row = opened && sources.library.getState().allLibs.find((l) => l.items?.some((i) => sharedKey(i) === opened.url));
      const r = routeLink(text, sources.list ?? [], (id) => !!sources.conns[id]?.signedIn, row?.source.id);
      const remember = () => {
        if (!opened || !recent) return;
        recent.opened(opened);
        const clientFor = (host: string) =>
          Object.values(sources.conns).find((c) => c.signedIn && new URL(c.source.url).host === host)?.client;
        void linkTitle(opened.url, { clientFor, fetch: (...a) => fetch(...a), read: (at) => pageStart(at) }).then((t) =>
          recent.retitle(opened.url, t),
        );
      };
      switch (r.kind) {
        case "open":
          setMessage("");
          nav({ type: "open", source: r.source, id: r.id, at: r.at });
          return true;
        case "sign-in":
          setMessage(`Sign in to ${r.host} to open this`);
          nav({ type: "push", screen: { name: "add-source", url: r.origin, toOpen: true, link: text } });
          return true;
        case "shared":
          setMessage("");
          remember();
          nav({ type: "push", screen: { name: "shared-copy", source: r.source, slug: r.slug, place: r.place } });
          return true;
        case "door": {
          setMessage("");
          const { source, origin, token, url } = r;
          const client = sources.conns[source]?.client;
          // A server that doesn't share artifacts themselves has at most a page to say so.
          void (client ? askServer(client, "share") : Promise.resolve(undefined)).then((can) => {
            if (!current() || (latest && !latest())) return;
            if (can === false) void systemScreen(() => WebBrowser.openBrowserAsync(url));
            else nav({ type: "push", screen: { name: "share-door", source, origin, token } });
          });
          return true;
        }
        case "web":
          remember();
          void systemScreen(() => WebBrowser.openBrowserAsync(r.url));
          return true;
        case "ignore":
          return true;
        case "invalid":
          setMessage("That isn't a Cadenza link.");
          return false;
      }
    },
    [sources, nav, recent, ask, beginLink],
  );
  return { open, message, clear: () => setMessage("") };
}
