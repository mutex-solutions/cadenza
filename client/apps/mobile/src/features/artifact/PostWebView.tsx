import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { ActivityIndicator, Linking, StyleSheet, View, useWindowDimensions } from "react-native";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { WebView, type WebViewMessageEvent } from "react-native-webview";
import type { ShouldStartLoadRequest } from "react-native-webview/lib/WebViewTypes";
import type { Spot } from "@cadenza/app-transport/api";
import { fromHost, jsCall, type HostMarker, type HostPost } from "../../lib/bridge";
import { newBridgeKey } from "../../native/bridgeKey";
import { fileOrigins, sawFileLink } from "../../lib/fileOrigins";
import { buildHostHtml } from "../../lib/hostHtml";
import { fileHints } from "../../lib/kept/files";
import { useTheme } from "../../theme";
import { TypeContext } from "../../ui/Text";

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

/**
 * Shows posts with the shared viewer, as tall as its content, so the screen's one scroll view scrolls it with everything
 * above it; in full screen it fills the screen instead, without reloading. The WebView is created after the first frame so
 * the screen appears at once.
 */
export function PostWebView(props: Props) {
  const { colors, scheme } = useTheme();
  const { scale, sans, mono } = useContext(TypeContext);
  const web = useRef<Web>(null);
  const [mounted, setMounted] = useState(false);
  // null while the phone is still reading its kept copy.
  const [viewerJs, setViewerJs] = useState<string | null | undefined>(props.viewer ? null : undefined);
  /** Counts the pages loaded: another look (light or dark, text size) loads a new, empty one. 0 until the first is ready. */
  const [ready, setReady] = useState(0);
  const [height, setHeight] = useState(0);
  const [origins, setOrigins] = useState(() => fileOrigins(props.serverUrl));
  const key = useMemo(newBridgeKey, []);
  const html = useMemo(
    () =>
      buildHostHtml({
        serverUrl: props.serverUrl,
        theme: scheme,
        key,
        ...(viewerJs ? { viewerJs } : {}),
        fileOrigins: origins,
        type: { scale, sans, mono },
        colors: {
          bg: colors.bg,
          surface: colors.sheet2,
          line: colors.line,
          text: colors.text,
          text2: colors.text2,
          muted: colors.muted,
          accent: colors.accent,
          good: colors.good,
          bad: colors.danger,
          warn: colors.warn,
        },
      }),
    [props.serverUrl, scheme, key, colors, scale, sans, mono, viewerJs, origins],
  );

  const window = useWindowDimensions();
  const insets = useSafeAreaInsets();
  const screen = Math.round(window.height - insets.top - insets.bottom);
  useEffect(() => {
    if (ready) web.current?.injectJavaScript(jsCall("screen", screen));
  }, [ready, screen]);

  const { viewer, full } = props;
  useEffect(() => {
    let live = true;
    const show = (js?: string) => {
      if (live) setViewerJs(js);
    };
    void viewer?.().then(show, () => show());
    return () => {
      live = false;
    };
  }, [viewer]);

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

  // Drawing again reloads the web page, so what arrives in full screen waits.
  const drawn = useRef<(Pick<Props, "posts" | "markers"> & { on: number }) | null>(null);
  useEffect(() => {
    if (!ready || full) return;
    const last = drawn.current;
    if (last?.on === ready && last.posts === props.posts && last.markers === props.markers) return;
    drawn.current = { posts: props.posts, markers: props.markers, on: ready };
    web.current?.injectJavaScript(jsCall("render", props.posts));
    for (const [postId, list] of Object.entries(props.markers)) web.current?.injectJavaScript(jsCall("markers", postId, list));
  }, [ready, full, props.posts, props.markers]);

  // After drawing, so a new page has the post to pick on.
  useEffect(() => {
    if (!ready) return;
    if (props.pickFor) web.current?.injectJavaScript(jsCall("pick", props.pickFor));
    else web.current?.injectJavaScript(jsCall("cancelPick"));
  }, [ready, props.pickFor]);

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
    setReady(0);
    setOrigins(now);
  }

  function onMessage(e: WebViewMessageEvent) {
    const m = fromHost(e.nativeEvent.data, key);
    if (!m) return;
    switch (m.type) {
      case "ready":
        setReady((n) => n + 1);
        props.onFull(false);
        break;
      case "resolve":
        props.resolveFile(m.sha256).then(
          (url) => answerFile(m.id, html, m.sha256, url),
          () => web.current?.injectJavaScript(jsCall("resolved", m.id, null)),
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
    <View
      testID="post-view"
      style={[full ? StyleSheet.absoluteFill : { height: Math.max(height, ready ? 1 : 160) }, { backgroundColor: colors.bg }]}
    >
      {!ready ? <ActivityIndicator style={StyleSheet.absoluteFill} color={colors.muted} /> : null}
      {mounted && viewerJs !== null ? (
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
    </View>
  );
}
