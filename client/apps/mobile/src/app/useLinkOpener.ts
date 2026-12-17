import { useCallback, useState } from "react";
import * as WebBrowser from "expo-web-browser";
import { routeLink } from "../features/links/route";
import { useShell } from "./shell";

/**
 * Opening a link (R46): an artifact on a source you're signed in to opens;
 * otherwise "Sign in to <server> to open this" leads to adding that server;
 * public and shared pages open read-only in the browser. message is what the
 * Open a link sheet says when it can't open the link itself.
 */
export function useLinkOpener() {
  const { sources, nav } = useShell();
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
        case "web":
          void WebBrowser.openBrowserAsync(r.url);
          return true;
        case "ignore":
          return true;
        case "invalid":
          setMessage("That isn't a Cadenza link.");
          return false;
      }
    },
    [sources, nav],
  );
  return { open, message, clear: () => setMessage("") };
}
