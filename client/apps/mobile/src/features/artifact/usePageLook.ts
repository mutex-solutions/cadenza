import { useContext, useEffect, useMemo, useRef, useState, type RefObject } from "react";
import { Platform, useWindowDimensions } from "react-native";
import type { WebView } from "react-native-webview";
import { jsCall } from "../../lib/bridge";
import { hostLook } from "../../lib/hostHtml";
import { useTheme } from "../../theme";
import { TypeContext } from "../../ui/Text";

/** The look the page is made with, and each later one put on it while it is open. */
export function usePageLook(web: RefObject<Pick<WebView, "injectJavaScript"> | null>, ready: boolean, loads: number) {
  const { colors, scheme } = useTheme();
  const { scale: own, sans, mono } = useContext(TypeContext);
  const { fontScale } = useWindowDimensions();
  // Android enlarges the text of a page by the phone's text size itself; an iPhone leaves that to the page.
  const scale = Platform.OS === "ios" ? own * fontScale : own;
  const look = useMemo(
    () => ({
      theme: scheme,
      type: { scale, sans, mono },
      colors: {
        bg: colors.bg,
        surface: colors.sheet2,
        line: colors.line,
        text: colors.text,
        text2: colors.text2,
        muted: colors.muted,
        edge: colors.edge,
        mutedOnFill: colors.mutedOnFill,
        accent: colors.accent,
        good: colors.good,
        bad: colors.danger,
        warn: colors.warn,
        ...colors.agents,
      },
    }),
    [scheme, colors, scale, sans, mono],
  );
  // The page keeps the look it was made with: another one is put on it (below), since loading it again would lose where
  // the reader is, Contents and what they opened.
  const [firstLook] = useState(look);

  const lookOnPage = useRef(firstLook);
  useEffect(() => {
    if (!ready || lookOnPage.current === look) return;
    lookOnPage.current = look;
    const { theme, css } = hostLook(look);
    web.current?.injectJavaScript(jsCall("look", theme, css));
  }, [web, ready, loads, look]);

  return {
    firstLook,
    /** The page was loaded: it has its first look again. */
    drawnNew: () => {
      lookOnPage.current = firstLook;
    },
  };
}
