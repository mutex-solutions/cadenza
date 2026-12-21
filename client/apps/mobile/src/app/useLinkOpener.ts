import { useCallback, useState } from "react";
import * as WebBrowser from "expo-web-browser";
import { linkOpened } from "@cadenza/app-state";
import { routeLink } from "../features/links/route";
import { linkTitle } from "./recent";
import { useShell } from "./shell";

/**
 * Opens a pasted or tapped link; message is what the Open a link sheet says when it can't. A public or shared page
 * opens in the in-app browser and stays in Recently viewed, named once its title is known.
 */
export function useLinkOpener() {
  const { sources, nav, recent } = useShell();
  const [message, setMessage] = useState("");
  const open = useCallback(
    (text: string): boolean => {
      const r = routeLink(text, sources.list ?? [], (id) => !!sources.conns[id]?.signedIn);
      switch (r.kind) {
        case "open":
          setMessage("");
          nav({ type: "open", source: r.source, id: r.id });
          return true;
        case "sign-in":
          setMessage(`Sign in to ${r.host} to open this`);
          nav({ type: "push", screen: { name: "add-source", url: r.origin } });
          return true;
        case "web": {
          const opened = linkOpened(text);
          if (opened && recent) {
            recent.opened(opened);
            const clientFor = (host: string) =>
              Object.values(sources.conns).find((c) => c.signedIn && new URL(c.source.url).host === host)?.client;
            void linkTitle(opened.url, { clientFor, fetch: (...a) => fetch(...a) }).then((t) => recent.retitle(opened.url, t));
          }
          void WebBrowser.openBrowserAsync(r.url);
          return true;
        }
        case "ignore":
          return true;
        case "invalid":
          setMessage("That isn't a Cadenza link.");
          return false;
      }
    },
    [sources, nav, recent],
  );
  return { open, message, clear: () => setMessage("") };
}
