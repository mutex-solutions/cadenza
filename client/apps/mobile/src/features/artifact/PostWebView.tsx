import { useEffect, useMemo, useRef, useState } from "react";
import { ActivityIndicator, Linking, StyleSheet, useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { WebView, type WebViewMessageEvent } from "react-native-webview";
import type { ShouldStartLoadRequest } from "react-native-webview/lib/WebViewTypes";
import type { PagePlace } from "@cadenza/app-state";
import type { Spot } from "@cadenza/app-transport/api";
import { fromHost, jsCall, type BridgeMessage, type HostMarker, type HostPost } from "../../lib/bridge";
import { newBridgeKey } from "../../native/bridgeKey";
import { fileOrigins, sawFileLink } from "../../lib/fileOrigins";
import { buildHostHtml } from "../../lib/hostHtml";
import { fileHints } from "../../lib/kept/files";
import { keepPageLook, readPageLooks, type PageLooks } from "../../lib/pageLooks";
import { secureStore } from "../../native/secureStore";
import type { HostQuestion, QuestionAct } from "../../lib/hostQuestions";
import { useTheme } from "../../theme";
import { SidewaysArea } from "../../../modules/cadenza-sideways";
import { EDGE_SWIPE_WIDE_WIDTH } from "../../ui/EdgeSwipe";
import { layoutFor } from "../../lib/layout";
import { usePageLook } from "./usePageLook";
import { usePageQuestions } from "./usePageQuestions";
import { useViewerScript } from "./useViewerScript";

// The package's class defaults its extra props to `undefined`, which makes
// all props `never` under strict React 19 types; pin them to "none".
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
const Web = WebView<{}>;
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
type Web = WebView<{}>;

/** A page to open on a post, once; another request is another object. */
export interface GoTo {
  postId: string;
  place: PagePlace;
  /** push: a step Back returns from. */
  how: "push" | "replace";
}

interface Props {
  serverUrl: string;
  posts: HostPost[];
  /** Comment markers per post id. */
  markers: Record<string, HostMarker[]>;
  resolveFile: (sha256: string) => Promise<string>;
  /** The viewer's script as the phone kept it, if it did; without one the page loads it from the server. */
  viewer?: () => Promise<string | undefined>;
  /** A part of the viewer (charts, diagrams) as the phone kept it or the server gives it; without it the page asks the server. */
  part?: (name: string) => Promise<string | undefined>;
  /** Opens a PDF or download the phone kept, when the viewer offers it because the server can't be reached. */
  openKept?: (sha256: string) => void;
  /** The text of a file the phone kept, for the viewer's preview of notes or a table. */
  readKept?: (sha256: string) => Promise<string | undefined>;
  onSpot?: (postId: string, spot: Spot | null) => void;
  /** A post to pick a spot on (Comment on a part); null stops picking. */
  pickFor?: string | null;
  onMarker?: (id: string) => void;
  /** A paged post moved to another page. */
  onPage?: (m: Extract<BridgeMessage, { type: "page" }>) => void;
  /** The posts were drawn anew, each from its start: steps through the pages before are gone. */
  onDraw?: () => void;
  /** Opens a page of a post as soon as that post is drawn. */
  go?: GoTo | null;
  /** A paged post asks the screen to scroll by this much. */
  onScrollBy?: (px: number) => void;
  /** Where this view starts in the screen's scroll view. */
  onTop?: (y: number) => void;
  /** Receives the way to run script in the viewer, and null when the view is gone. */
  inject?: { current: ((js: string) => void) | null };
  /** The questions the agent put at a part of the post shown, and what a tap on one asks for. */
  questions?: HostQuestion[];
  onQuestion?: (id: string, act: QuestionAct, choice?: number) => void;
  /** Those whose part the page doesn't have: they are for the screen to show. */
  onUnplaced?: (ids: string[]) => void;
  /** A question to look for in the page; a new object asks again. onWhere hears how far down it is. */
  find?: { id: string } | null;
  onWhere?: (id: string, px: number) => void;
  /** Where the questions on the page shown are, from its top. */
  onPlaces?: (list: Extract<BridgeMessage, { type: "places" }>["list"]) => void;
  /** A web page fills the screen. */
  full: boolean;
  onFull: (on: boolean) => void;
}

/** The window left around the view, to scroll the screen by, before a web page takes the drags on it. */
const WEB_PAGE_ROOM = 90;

function hasWebPage(post: HostPost): boolean {
  return post.attachments.some((a) => {
    const slots = (a.data as { slots?: { block?: string }[] } | undefined)?.slots;
    return a.file?.type === "text/html" || (Array.isArray(slots) && slots.some((s) => s?.block === "webpage"));
  });
}

/** Is this navigation the host page itself (allowed), rather than a link (opened outside)? */
function isHostLoad(url: string, serverUrl: string): boolean {
  return url === "about:blank" || url === "about:srcdoc" || url === serverUrl || url === `${serverUrl}/`;
}

/** What the reader chose before for single web pages; null until they are read, and the page is built after that. */
function useKeptLooks(): PageLooks | null {
  const [looks, setLooks] = useState<PageLooks | null>(null);
  useEffect(() => {
    let live = true;
    void readPageLooks(secureStore).then((kept) => live && setLooks(kept));
    return () => {
      live = false;
    };
  }, []);
  return looks;
}

/**
 * Shows posts with the shared viewer, as tall as its content, so the screen's one scroll view scrolls it with everything
 * above it; in full screen it fills the screen instead, without reloading. The WebView is created after the first frame so
 * the screen appears at once.
 */
export function PostWebView(props: Props) {
  const { colors } = useTheme();
  const web = useRef<Web>(null);
  const [mounted, setMounted] = useState(false);
  const viewerJs = useViewerScript(props.viewer);
  const looks = useKeptLooks();
  const [ready, setReady] = useState(false);
  // Goes up each time the page loaded: a new page is empty, also when nothing here changed.
  const [loads, setLoads] = useState(0);
  const [height, setHeight] = useState(0);
  const [origins, setOrigins] = useState(() => fileOrigins(props.serverUrl));
  const key = useMemo(newBridgeKey, []);
  const { firstLook, drawnNew } = usePageLook(web, ready, loads);
  const html = useMemo(
    () =>
      buildHostHtml({
        serverUrl: props.serverUrl,
        ...firstLook,
        key,
        ...(viewerJs ? { viewerJs } : {}),
        fileOrigins: origins,
        ...(looks ? { pageLooks: looks } : {}),
      }),
    [props.serverUrl, firstLook, key, viewerJs, origins, looks],
  );

  const window = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const screen = Math.round(window.height - insets.top - insets.bottom);
  useEffect(() => {
    if (ready) web.current?.injectJavaScript(jsCall("screen", screen));
  }, [ready, loads, screen]);

  const { full, inject } = props;
  useEffect(() => {
    if (!inject) return;
    inject.current = (js) => web.current?.injectJavaScript(js);
    return () => {
      inject.current = null;
    };
  }, [inject]);
  useEffect(() => {
    let inner = 0;
    const outer = requestAnimationFrame(() => {
      inner = requestAnimationFrame(() => setMounted(true));
    });
    return () => {
      cancelAnimationFrame(outer);
      cancelAnimationFrame(inner);
    };
  }, []);

  useEffect(() => {
    if (ready && !full) web.current?.injectJavaScript(jsCall("leaveFullScreen"));
  }, [ready, full]);

  // Drawing again reloads web pages and starts a paged post over, so what arrives in full screen waits, a new reply only
  // changes the pins, and a post is drawn again only when it changed or one of its files didn't load.
  const drawn = useRef<(Pick<Props, "posts" | "markers"> & { json: string }) | null>(null);
  const fileFailed = useRef(false);
  /** The page each post was on last, to draw it there again. */
  const pageOf = useRef<Record<string, PagePlace>>({});
  const went = useRef<GoTo | null>(null);
  const { posts, markers, go, onDraw } = props;
  useEffect(() => {
    if (!ready || full) return;
    const run = (js: string) => web.current?.injectJavaScript(js);
    const last = drawn.current;
    const json = last?.posts === posts ? last.json : JSON.stringify(posts);
    const redraw = !last || last.json !== json || (last.posts !== posts && fileFailed.current);
    const to = go && go !== went.current && posts.some((p) => p.id === go.postId) ? go : null;
    if (to) went.current = to;
    if (redraw) {
      fileFailed.current = false;
      const at = posts.flatMap((p) => {
        const place = to?.postId === p.id ? to.place : pageOf.current[p.id];
        return place ? [[p.id, place] as const] : [];
      });
      run(at.length ? jsCall("render", posts, Object.fromEntries(at)) : jsCall("render", posts));
      onDraw?.();
    } else if (to) run(jsCall("openPage", to.postId, to.place, to.how));
    if (redraw) for (const [postId, list] of Object.entries(markers)) run(jsCall("markers", postId, list));
    else if (last.markers !== markers)
      for (const postId of new Set([...Object.keys(last.markers), ...Object.keys(markers)]))
        run(jsCall("markers", postId, markers[postId] ?? []));
    drawn.current = { posts, markers, json };
  }, [ready, loads, full, posts, markers, go, onDraw]);

  // After drawing, so a new page has the post to pick on.
  useEffect(() => {
    if (!ready) return;
    if (props.pickFor) web.current?.injectJavaScript(jsCall("pick", props.pickFor));
    else web.current?.injectJavaScript(jsCall("cancelPick"));
  }, [ready, loads, props.pickFor]);

  // A page keeps its policy: one that can't draw from where the files are is loaded again, and asks for them anew.
  const page = useRef(html);
  useEffect(() => {
    page.current = html;
  }, [html]);
  function answerFile(id: number, asked: string, sha256: string, url: string) {
    if (page.current !== asked) return;
    sawFileLink(props.serverUrl, url);
    const now = fileOrigins(props.serverUrl);
    const type = fileHints(props.posts.flatMap((p) => p.attachments))[sha256]?.type ?? "";
    if (now === origins || !/^(image|video)\//.test(type)) return web.current?.injectJavaScript(jsCall("resolved", id, url));
    drawn.current = null;
    setReady(false);
    setOrigins(now);
  }

  const postId = props.posts[0]?.id;
  usePageQuestions(web, { ready, loads, full, postId }, props.questions, props.find);

  function onMessage(e: WebViewMessageEvent) {
    const m = fromHost(e.nativeEvent.data, key);
    if (!m) return;
    switch (m.type) {
      case "ready":
        drawn.current = null;
        drawnNew();
        setReady(true);
        setLoads((n) => n + 1);
        props.onFull(false);
        break;
      case "resolve":
        props.resolveFile(m.sha256).then(
          (url) => answerFile(m.id, html, m.sha256, url),
          () => {
            fileFailed.current = true;
            web.current?.injectJavaScript(jsCall("resolved", m.id, null));
          },
        );
        break;
      case "open":
        void Linking.openURL(m.url);
        break;
      case "openKept":
        props.openKept?.(m.sha256);
        break;
      case "read": {
        const answer = (text?: string) => web.current?.injectJavaScript(jsCall("resolved", m.id, text ?? null));
        if (props.readKept) props.readKept(m.sha256).then(answer, () => answer());
        else answer();
        break;
      }
      case "part": {
        const answer = (text?: string) => web.current?.injectJavaScript(jsCall("part", m.name, text ?? null));
        if (props.part) props.part(m.name).then(answer, () => answer());
        else answer();
        break;
      }
      case "spot":
        props.onSpot?.(m.postId, m.spot);
        break;
      case "marker":
        props.onMarker?.(m.id);
        break;
      case "height":
        setHeight(m.px);
        break;
      case "fullscreen":
        props.onFull(m.on);
        break;
      case "pageLook":
        // Kept for the next time; the open page already shows it.
        void keepPageLook(secureStore, m.sha256, m.look);
        break;
      case "page":
        pageOf.current[m.postId] = { page: m.page };
        props.onPage?.(m);
        break;
      case "scrollBy":
        props.onScrollBy?.(m.px);
        break;
      case "question":
        props.onQuestion?.(m.id, m.act, m.choice);
        break;
      case "unplaced":
        if (m.postId === postId) props.onUnplaced?.(m.ids);
        break;
      case "where":
        props.onWhere?.(m.id, m.px);
        break;
      case "places":
        props.onPlaces?.(m.list);
        break;
      case "error":
        break;
    }
  }

  function onShouldStart(req: ShouldStartLoadRequest): boolean {
    if (isHostLoad(req.url, props.serverUrl)) return true;
    if (!req.isTopFrame && req.url.startsWith("about:srcdoc#")) return true;
    // Every other navigation is a link: never load it inside the viewer.
    if (/^https?:\/\//i.test(req.url) && req.isTopFrame) void Linking.openURL(req.url);
    return false;
  }

  return (
    <SidewaysArea
      testID="post-view"
      edge={layoutFor(window.width).cls === "compact" ? 0 : EDGE_SWIPE_WIDE_WIDTH}
      onLayout={(e) => props.onTop?.(e.nativeEvent.layout.y)}
      style={[full ? StyleSheet.absoluteFill : { height: Math.max(height, ready ? 1 : 160) }, { backgroundColor: colors.bg }]}
    >
      {!ready ? <ActivityIndicator style={StyleSheet.absoluteFill} color={colors.muted} /> : null}
      {mounted && viewerJs !== null && looks !== null ? (
        <Web
          ref={web}
          style={{ flex: 1, backgroundColor: colors.bg, opacity: ready ? 1 : 0 }}
          scrollEnabled={false}
          // Otherwise Android's scroll view takes every drag from the web page.
          nestedScrollEnabled={full || (height <= screen - WEB_PAGE_ROOM && props.posts.some(hasWebPage))}
          source={{ html, baseUrl: props.serverUrl }}
          originWhitelist={[props.serverUrl, "about:*"]}
          onMessage={onMessage}
          onShouldStartLoadWithRequest={onShouldStart}
          javaScriptEnabled
          domStorageEnabled={false}
          javaScriptCanOpenWindowsAutomatically={false}
          setSupportMultipleWindows={false}
          allowFileAccess={false}
          allowFileAccessFromFileURLs={false}
          allowUniversalAccessFromFileURLs={false}
          geolocationEnabled={false}
          mediaPlaybackRequiresUserAction
          allowsFullscreenVideo
          // Not incognito: the HTTP cache keeps the viewer's parts between visits,
          // which makes opening a thread fast. The page holds no login token.
          incognito={false}
          cacheEnabled
          cacheMode="LOAD_DEFAULT"
          thirdPartyCookiesEnabled={false}
          sharedCookiesEnabled={false}
          mixedContentMode="never"
          webviewDebuggingEnabled={__DEV__}
        />
      ) : null}
    </SidewaysArea>
  );
}
