import { LitContext } from "../sharing/useMentions";
import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { ActivityIndicator, Linking, StyleSheet, useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { WebView, type WebViewMessageEvent } from "react-native-webview";
import type { CommentPlace } from "@cadenza/app-state";
import type { Spot } from "@cadenza/app-transport/api";
import { fromHost, jsCall, type BridgeMessage, type HostMarker, type HostPost } from "../../lib/bridge";
import { newBridgeKey } from "../../native/bridgeKey";
import { fileOrigins, sawFileLink } from "../../lib/fileOrigins";
import { buildHostHtml } from "../../lib/hostHtml";
import { fileHints } from "../../lib/kept/files";
import type { HostComments } from "../../lib/hostComments";
import type { HostQuestion, QuestionAct } from "../../lib/hostQuestions";
import { useTheme } from "../../theme";
import { SidewaysArea } from "../../../modules/cadenza-sideways";
import { PageStopped } from "./PageStopped";
import { usePageComments } from "./useBlockComments";
import { useDrawnPosts, type GoTo } from "./useDrawnPosts";
import { useAfterFirstFrame } from "./useAfterFirstFrame";
import { useFlood } from "./useFlood";
import { linkFor, statusOf, useTellAway } from "./pageFiles";
import { usePageLook } from "./usePageLook";
import { usePageMoves } from "./usePageMoves";
import { usePageQuestions } from "./usePageQuestions";
import { useViewerAgain } from "./useViewerAgain";
import { useViewerScript } from "./useViewerScript";

// The package's class defaults its extra props to `undefined`, which makes
// all props `never` under strict React 19 types; pin them to "none".
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
const Web = WebView<{}>;
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
type Web = WebView<{}>;

interface Props {
  serverUrl: string;
  posts: HostPost[];
  /** Comment markers per post id. */
  markers: Record<string, HostMarker[]>;
  /** again: by a new link, as what the last one gave didn't come. */
  resolveFile: (sha256: string, again?: boolean) => Promise<string>;
  /** The source is known to be out of reach; files that didn't load are asked for again when it isn't any more. */
  away?: boolean;
  /** The viewer's script as the phone kept it, if it did; without one the page loads it from the server. */
  viewer?: () => Promise<string | undefined>;
  /** A part of the viewer (charts, diagrams) as the phone kept it or the server gives it; without it the page asks the server. */
  part?: (name: string) => Promise<string | undefined>;
  /** Opens a PDF or download the phone kept, when the viewer offers it because the server can't be reached. */
  openKept?: (sha256: string) => void;
  /** The text of a file the phone kept, for the viewer's preview of notes or a table. */
  readKept?: (sha256: string) => Promise<string | undefined>;
  /** Saves an opened picture or video on the phone, or hands it to another app. */
  saveFile?: (sha256: string) => Promise<string>;
  sendFile?: (sha256: string) => Promise<string>;
  /** The words for a spot are being written: once they are sent or left, an opened picture drops its new pin. */
  commenting?: boolean;
  onSpot?: (postId: string, spot: Spot | null) => void;
  /** A post to pick a spot on (Comment on a part); null stops picking. */
  pickFor?: string | null;
  onMarker?: (id: string) => void;
  /** The comment buttons of the post shown; none where nobody would get a comment. One on an opened picture comes as onSpot. */
  comments?: HostComments;
  onComment?: (postId: string, place: CommentPlace) => void;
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
  questionCounts?: Record<string, number>;
  onQuestion?: (id: string, act: QuestionAct, choice?: number) => void;
  /** Those whose part the page doesn't have: they are for the screen to show. */
  onUnplaced?: (ids: string[]) => void;
  /** A question to look for in the page; a new object asks again. onWhere hears how far down it is. */
  find?: { id: string } | null;
  onWhere?: (id: string, px: number) => void;
  /** Where the questions on the page shown are, from its top. */
  onPlaces?: (list: Extract<BridgeMessage, { type: "places" }>["list"]) => void;
  /** A web page or an opened picture fills the screen. */
  full: boolean;
  onFull: (on: boolean) => void;
  /** How far from the window's left a swipe is the screen's own (dp). */
  edge?: number;
}

/** The window left around the view, to scroll the screen by, before a web page takes the drags on it. */
const WEB_PAGE_ROOM = 90;

function hasWebPage(post: HostPost): boolean {
  return post.attachments.some((a) => {
    const slots = (a.data as { slots?: { block?: string }[] } | undefined)?.slots;
    return a.file?.type === "text/html" || (Array.isArray(slots) && slots.some((s) => s?.block === "webpage"));
  });
}

/** What the page reads by itself, so it has to be allowed to where the file is; the rest the app opens. */
const isRead = (f: { type: string; name?: string } | undefined) =>
  !!f && (/^(image|video|text)\//.test(f.type) || /\.(txt|text|md|markdown|log|csv|tsv)$/i.test(f.name ?? ""));

/** One signs the page's messages, the other lets its scripts run. */
const newKeys = () => [newBridgeKey(), newBridgeKey()] as const;

/** Nobody taps two links in this time (ms). */
const LINK_PAUSE = 500;

/** Opens a link outside the app, one at a time. */
function useLinks() {
  const last = useRef(0);
  return (url: string) => {
    if (Date.now() - last.current < LINK_PAUSE) return;
    last.current = Date.now();
    void Linking.openURL(url);
  };
}

/**
 * Shows posts with the shared viewer, as tall as its content, so the screen's one scroll view scrolls it with everything
 * above it; in full screen it fills the screen instead, without reloading. The WebView is created after the first frame so
 * the screen appears at once.
 */
export function PostWebView(props: Props) {
  const { colors } = useTheme();
  const web = useRef<Web>(null);
  const mounted = useAfterFirstFrame();
  const viewerJs = useViewerScript(props.viewer);
  const viewerAgain = useViewerAgain(web);
  const [ready, setReady] = useState(false);
  // Goes up each time the page loaded: a new page is empty, also when nothing here changed.
  const [loads, setLoads] = useState(0);
  const [height, setHeight] = useState(0);
  const [origins, setOrigins] = useState(() => fileOrigins(props.serverUrl));
  // Replace only the dead native view. Keep the scroll height, page positions and native draft sheets.
  const [generation, restart] = useState(0);
  const [key, nonce] = useMemo(newKeys, [generation]);
  function lostPage() {
    setReady(false);
    restart((n) => n + 1);
  }
  const { firstLook, drawnNew } = usePageLook(web, ready, loads);
  const html = useMemo(
    () =>
      buildHostHtml({
        serverUrl: props.serverUrl,
        ...firstLook,
        key,
        nonce,
        ...(viewerJs ? { viewerJs } : {}),
        fileOrigins: origins,
      }),
    [props.serverUrl, firstLook, key, nonce, viewerJs, origins],
  );

  const flood = useFlood(() => props.onFull(false));
  const moves = usePageMoves(props.serverUrl, { html, generation, loads }, lostPage);

  const window = useWindowDimensions();
  // Android gives a page the phone's text size only when it is made. An open one is told each change seen since; before
  // one nothing is said, as React Native may have an older size: it looks only as the app comes back to the front.
  const [textSize, setTextSize] = useState<{ scale: number; zoom?: number }>({ scale: window.fontScale });
  if (textSize.scale !== window.fontScale) setTextSize({ scale: window.fontScale, zoom: Math.round(window.fontScale * 100) });
  const insets = useSafeAreaInsets();
  const screen = Math.round(window.height - insets.top - insets.bottom);
  useEffect(() => {
    if (ready) web.current?.injectJavaScript(jsCall("screen", screen));
  }, [ready, loads, screen]);

  useTellAway(web, { ready, loads }, !!props.away);
  const { full, inject } = props;
  useEffect(() => {
    if (!inject) return;
    inject.current = (js) => web.current?.injectJavaScript(js);
    return () => {
      inject.current = null;
    };
  }, [inject]);
  useEffect(() => {
    if (ready && !full) web.current?.injectJavaScript(jsCall("leaveFullScreen"));
  }, [ready, full]);

  // Before drawing: the page draws the buttons with the post.
  usePageComments(web, { ready, loads }, props.comments);
  const lit = useContext(LitContext);
  const { drawn, filesMissing, pageOf } = useDrawnPosts(web, { ready, loads }, { ...props, comments: !!props.comments?.write });

  const highlighted = useRef(false);
  useEffect(() => {
    if (!ready || (!lit && !highlighted.current)) return;
    web.current?.injectJavaScript(jsCall("mentions", lit?.names ?? {}));
    highlighted.current = !!lit;
  }, [ready, loads, lit]);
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
  /** The files of the posts in the page. Those it draws may be older than the ones here (useDrawnPosts). */
  const filesShown = () => fileHints([...(drawn.current?.posts ?? []), ...props.posts].flatMap((p) => p.attachments));
  function answerFile(id: number, asked: string, sha256: string, url: string) {
    if (page.current !== asked) return;
    sawFileLink(props.serverUrl, url);
    const now = fileOrigins(props.serverUrl);
    if (now === origins || !isRead(filesShown()[sha256])) return web.current?.injectJavaScript(jsCall("resolved", id, url));
    drawn.current = null;
    setOrigins(now);
    lostPage();
  }

  const postId = props.posts[0]?.id;
  usePageQuestions(web, { ready, loads, full, postId }, props.questions, props.find, props.questionCounts);

  /** Tells the page what came of what it asked for; null when it failed or nobody does that here. */
  function answer(asked: Promise<string | undefined> | undefined, reply: (got: string | null) => string) {
    const tell = (got?: string) => {
      if (page.current === html) web.current?.injectJavaScript(reply(got ?? null));
    };
    if (asked) asked.then(tell, () => tell());
    else tell();
  }

  /** The page gets no file that isn't in what it shows. */
  function refuseFile(m: BridgeMessage) {
    if ("id" in m) web.current?.injectJavaScript(jsCall("resolved", m.id, null));
  }

  /** The page is there and empty: everything is drawn on it anew. */
  function pageReady() {
    drawn.current = null;
    drawnNew();
    viewerAgain.there();
    setReady(true);
    setLoads((n) => n + 1);
    props.onFull(false);
  }

  const openLink = useLinks();
  function onMessage(e: WebViewMessageEvent) {
    const m = fromHost(e.nativeEvent.data, key);
    if (!m) return flood.strange();
    if ("sha256" in m && !filesShown()[m.sha256]) return refuseFile(m);
    switch (m.type) {
      case "ready":
        pageReady();
        break;
      case "resolve":
        linkFor(m, props.resolveFile, filesMissing.current).then(
          (url) => answerFile(m.id, html, m.sha256, url),
          (e: unknown) => web.current?.injectJavaScript(jsCall("resolved", m.id, null, ...statusOf(e))),
        );
        break;
      case "open":
        openLink(m.url);
        break;
      case "openKept":
        props.openKept?.(m.sha256);
        break;
      case "read":
        answer(props.readKept?.(m.sha256), (text) => jsCall("resolved", m.id, text));
        break;
      case "saveFile":
        answer(props.saveFile?.(m.sha256), (how) => jsCall("resolved", m.id, how));
        break;
      case "sendFile":
        answer(props.sendFile?.(m.sha256), (how) => jsCall("resolved", m.id, how));
        break;
      case "part":
        answer(props.part?.(m.name), (text) => jsCall("part", m.name, text));
        break;
      case "spot":
        props.onSpot?.(m.postId, m.spot);
        break;
      case "mention":
        lit?.open(m.handle);
        break;
      case "marker":
        props.onMarker?.(m.id);
        break;
      case "comment":
        props.onComment?.(m.postId, { label: m.label, ...(m.spot ? { spot: m.spot } : {}) });
        break;
      case "height":
        setHeight(m.px);
        break;
      case "fullscreen":
        props.onFull(m.on);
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
        viewerAgain.refused();
        break;
    }
  }

  if (flood.flooded) return <PageStopped onOpen={() => flood.again(lostPage)} />;
  return (
    <SidewaysArea
      testID="post-view"
      edge={props.edge}
      onLayout={(e) => props.onTop?.(e.nativeEvent.layout.y)}
      style={[full ? StyleSheet.absoluteFill : { height: Math.max(height, ready ? 1 : 160) }, { backgroundColor: colors.bg }]}
    >
      {!ready ? <ActivityIndicator style={StyleSheet.absoluteFill} color={colors.muted} /> : null}
      {mounted && viewerJs !== null ? (
        <Web
          key={generation}
          onRenderProcessGone={lostPage}
          onContentProcessDidTerminate={lostPage}
          ref={web}
          style={{ flex: 1, backgroundColor: colors.bg, opacity: ready ? 1 : 0 }}
          scrollEnabled={false}
          textZoom={textSize.zoom}
          // Otherwise Android's scroll view takes every drag from the web page.
          nestedScrollEnabled={full || (height <= screen - WEB_PAGE_ROOM && props.posts.some(hasWebPage))}
          source={{ html, baseUrl: props.serverUrl }}
          // Every address comes to the app, which decides.
          originWhitelist={["*"]}
          onMessage={onMessage}
          {...moves}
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
