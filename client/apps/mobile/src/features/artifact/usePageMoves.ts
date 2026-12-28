import { useEffect, useRef } from "react";
import type { ShouldStartLoadRequest, WebViewNavigationEvent } from "react-native-webview/lib/WebViewTypes";
import { isEmptyPage } from "../../lib/hostFrames";

const isServer = (url: string, serverUrl: string) => /^https?:/i.test(url) && new URL(url).href === new URL(serverUrl).href;

/** The page itself, once (`open`: it is there), and the frames of its web pages load, nothing else: a tapped link comes as "open". */
function mayLoad(req: Pick<ShouldStartLoadRequest, "url" | "isTopFrame">, serverUrl: string, open: boolean): boolean {
  const { url } = req;
  if (url === "about:blank") return !(open && req.isTopFrame);
  if (isServer(url, serverUrl)) return !open;
  // Android doesn't say which frame it is. The empty document (lib/hostFrames), and a place in it or in an older viewer's.
  return !req.isTopFrame && (isEmptyPage(url) || url.replace(/#.*/, "") === "about:srcdoc");
}

/**
 * What the viewer's page may load. `loads` goes up when a page says that it is there: from then on the WebView has no
 * reason to ask for the server's address again, and a page that went elsewhere all the same is given up (`lost`).
 */
export function usePageMoves(serverUrl: string, page: { html: string; generation: number; loads: number }, lost: () => void) {
  const { html, generation, loads } = page;
  const there = useRef<{ html: string; generation: number }>(undefined);
  useEffect(() => {
    if (loads) there.current = { html, generation };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- another page is there only once it says so
  }, [loads]);
  const open = () => there.current?.html === html && there.current.generation === generation;
  return {
    onShouldStartLoadWithRequest: (req: ShouldStartLoadRequest) => mayLoad(req, serverUrl, open()),
    onLoadStart: ({ nativeEvent: { url } }: WebViewNavigationEvent) => {
      if (open() && /^https?:/i.test(url) && !isServer(url, serverUrl)) lost();
    },
  };
}
