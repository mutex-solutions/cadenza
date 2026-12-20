import { useContext, useEffect, useMemo, useRef, useState } from "react";
import { ActivityIndicator, Linking, StyleSheet, View } from "react-native";
import { WebView, type WebViewMessageEvent } from "react-native-webview";
import type { ShouldStartLoadRequest } from "react-native-webview/lib/WebViewTypes";
import type { Spot } from "@cadenza/app-transport/api";
import { fromHost, jsCall, type HostMarker, type HostPost } from "../../lib/bridge";
import { newBridgeKey } from "../../native/bridgeKey";
import { buildHostHtml } from "../../lib/hostHtml";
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
  onSpot?: (postId: string, spot: Spot | null) => void;
  /** A post to pick a spot on (Comment on a part); null stops picking. */
  pickFor?: string | null;
  onMarker?: (id: string) => void;
}

/** Is this navigation the host page itself (allowed), rather than a link (opened outside)? */
function isHostLoad(url: string, serverUrl: string): boolean {
  return url === "about:blank" || url === "about:srcdoc" || url === serverUrl || url === `${serverUrl}/`;
}

/**
 * Shows posts with the shared viewer, as tall as its content: the screen's
 * own scroll view scrolls it with the header and the cards above it, so
 * nothing is pinned over the body (UP-1). The WebView is created after the
 * first frame so the screen appears at once.
 */
export function PostWebView(props: Props) {
  const { colors, scheme } = useTheme();
  const { scale, sans, mono } = useContext(TypeContext);
  const web = useRef<Web>(null);
  const [mounted, setMounted] = useState(false);
  const [ready, setReady] = useState(false);
  const [height, setHeight] = useState(0);
  const key = useMemo(newBridgeKey, []);
  const html = useMemo(
    () =>
      buildHostHtml({
        serverUrl: props.serverUrl,
        theme: scheme,
        key,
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
    [props.serverUrl, scheme, key, colors, scale, sans, mono],
  );

  useEffect(() => {
    if (props.pickFor) web.current?.injectJavaScript(jsCall("pick", props.pickFor));
    else web.current?.injectJavaScript(jsCall("cancelPick"));
  }, [props.pickFor]);

  useEffect(() => {
    // Wait for the first frame to be drawn, then create the WebView.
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
    if (!ready) return;
    web.current?.injectJavaScript(jsCall("render", props.posts));
    for (const [postId, list] of Object.entries(props.markers)) web.current?.injectJavaScript(jsCall("markers", postId, list));
  }, [ready, props.posts, props.markers]);

  function onMessage(e: WebViewMessageEvent) {
    const m = fromHost(e.nativeEvent.data, key);
    if (!m) return;
    switch (m.type) {
      case "ready":
        setReady(true);
        break;
      case "resolve":
        props.resolveFile(m.sha256).then(
          (url) => web.current?.injectJavaScript(jsCall("resolved", m.id, url)),
          () => web.current?.injectJavaScript(jsCall("resolved", m.id, null)),
        );
        break;
      case "open":
        void Linking.openURL(m.url);
        break;
      case "spot":
        props.onSpot?.(m.postId, m.spot);
        break;
      case "marker":
        props.onMarker?.(m.id);
        break;
      case "height":
        setHeight(m.px);
        break;
      case "error":
        break;
    }
  }

  function onShouldStart(req: ShouldStartLoadRequest): boolean {
    if (isHostLoad(req.url, props.serverUrl)) return true;
    // Every other navigation is a link: never load it inside the viewer.
    if (/^https?:\/\//i.test(req.url) && req.isTopFrame) void Linking.openURL(req.url);
    return false;
  }

  return (
    <View testID="post-view" style={{ height: Math.max(height, ready ? 1 : 160), backgroundColor: colors.bg }}>
      {!ready ? <ActivityIndicator style={StyleSheet.absoluteFill} color={colors.muted} /> : null}
      {mounted ? (
        <Web
          ref={web}
          style={{ flex: 1, backgroundColor: colors.bg, opacity: ready ? 1 : 0 }}
          scrollEnabled={false}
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
          // Not incognito: the HTTP cache keeps /viewer/viewer.js between visits,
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
