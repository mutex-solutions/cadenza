import { useContext, useEffect, useImperativeHandle, useMemo, useRef, useState, type Ref } from "react";
import { ActivityIndicator, StyleSheet, useWindowDimensions, View } from "react-native";
import { WebView, type WebViewMessageEvent } from "react-native-webview";
import type { PageAction } from "@cadenza/note-editor/phone";
import { showKeyboard } from "../../../modules/cadenza-keyboard";
import { EditorLink, toPageScript, type EditorEvents } from "../../lib/notes/editorLink";
import { STYLE_FAMILIES, familiesOf } from "../../lib/monoFont";
import { editorPage } from "../../native/editorPage";
import { fontFiles } from "../../native/fontFiles";
import { LookContext, useTheme } from "../../theme";
import { TypeContext } from "../../ui/Text";
import { textFirst } from "./useNoteRoom";

// The package's class defaults its extra props to `undefined`, which makes
// all props `never` under strict React 19 types; pin them to "none".
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
const Web = WebView<{}>;
// eslint-disable-next-line @typescript-eslint/no-empty-object-type -- see above
type Web = WebView<{}>;

export interface NoteEditorHandle {
  /** Brings another version in, made from the text `from`; false when the person typed on meanwhile. */
  apply(next: string, from: string): Promise<boolean>;
  act(action: PageAction): void;
  /** Puts an attached picture at the caret. */
  picture(name: string): void;
  /** Takes the caret out of the text, and the keyboard goes: `Keyboard.dismiss` knows only the app's own fields. */
  rest(): void;
}

interface Props extends EditorEvents {
  ref?: Ref<NoteEditorHandle>;
  measure?: (height: number) => void;
  /** The note's text when the editor opens: the title is its first line. */
  text: string;
  /** Somebody else's note: the title is theirs, and no line of the text. */
  bodyOnly?: boolean;
  readOnly: boolean;
  vim: boolean;
  /** Where the page draws attached pictures from, by their name in the text. */
  names?: Record<string, string>;
  pictures: Record<string, string>;
}

/**
 * The note editor: the page of @cadenza/note-editor in a WebView. The page travels inside the app, reaches no
 * network, and gets no sign-in: only the text, the look, the app's fonts and the pictures named here.
 */
export function NoteEditorView(props: Props) {
  const { colors, scheme } = useTheme();
  const look = useContext(LookContext);
  // The page is kept out of the system's own text zoom (textZoom below), so its size goes in with ours.
  const scale = useContext(TypeContext).scale * useWindowDimensions().fontScale;
  const web = useRef<Web>(null);
  const [shown, setShown] = useState(false);
  const [page, setPage] = useState<string>();
  const [generation, restart] = useState(0);
  const events = useRef<EditorEvents>(props);
  events.current = props;
  const fresh = useRef(props.text.trim() === "" && !props.readOnly);
  const link: EditorLink = useMemo(
    () =>
      new EditorLink((m) => web.current?.injectJavaScript(toPageScript(m)), {
        onText: (text, how) => events.current.onText?.(text, how),
        onMention: (h) => events.current.onMention?.(h),
        onSelection: (s) => events.current.onSelection?.(s),
        onVimCommand: (c) => events.current.onVimCommand?.(c),
        onHardwareKeyboard: () => events.current.onHardwareKeyboard?.(),
        onShown: () => {
          setShown(true);
          // A new note is for writing: the caret waits in its title, the keyboard is up.
          if (fresh.current) {
            fresh.current = false;
            web.current?.requestFocus();
            link.act("focus");
            showKeyboard();
          }
          events.current.onShown?.();
        },
      }),
    [],
  );

  useEffect(() => {
    let live = true;
    void editorPage().then(
      (html) => live && setPage(html),
      () => undefined,
    );
    return () => {
      live = false;
    };
  }, []);

  // Once: later texts come through apply, so nothing typed is replaced.
  useEffect(() => {
    link.open({ text: props.text, titleLine: !props.bodyOnly, readOnly: props.readOnly, vim: props.vim, caretStays: textFirst() });
    return () => link.close();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- the text at opening only
  }, [link]);
  useEffect(() => link.readOnly(props.readOnly), [link, props.readOnly]);
  useEffect(() => link.vim(props.vim), [link, props.vim]);
  useEffect(() => link.mentions(props.names), [link, props.names]);
  useEffect(() => link.pictures(props.pictures), [link, props.pictures]);
  useEffect(() => {
    link.look({ mode: scheme, style: look.style, scheme: look.scheme, font: look.font, scale });
  }, [link, scheme, look.style, look.scheme, look.font, scale]);
  useEffect(() => {
    let live = true;
    const f = look.style === "terminal" ? familiesOf(look.font) : STYLE_FAMILIES[look.style];
    void fontFiles([f.mono, f.sans]).then((fonts) => live && fonts.length && link.fonts(fonts));
    return () => {
      live = false;
    };
  }, [link, look.style, look.font]);

  useImperativeHandle(
    props.ref,
    () => ({
      apply: (next, from) => link.apply(next, from),
      act: (action) => link.act(action),
      picture: (name) => link.picture(name, name),
      rest: () => web.current?.injectJavaScript("document.activeElement?.blur();true;"),
    }),
    [link],
  );

  // Android subscribes again when any one of these changes. The link already forwards to the latest handlers.
  const bridge = useMemo(
    () => ({
      // Every address comes to the app, which decides.
      originWhitelist: ["*"],
      onMessage: (e: WebViewMessageEvent) => link.receive(e.nativeEvent.data),
      onShouldStartLoadWithRequest: (req: { url: string }) => req.url === "about:blank",
      // It went to another page all the same: a new one takes its place, and the app's copy of the text goes in.
      onLoadStart: (e: { nativeEvent: { url: string } }) => {
        if (/^https?:/i.test(e.nativeEvent.url)) restart((n) => n + 1);
      },
    }),
    [link],
  );

  return (
    <View
      testID="note-editor"
      onLayout={props.measure ? (e) => props.measure?.(e.nativeEvent.layout.height) : undefined}
      style={[styles.page, { backgroundColor: colors.bg }]}
    >
      {!shown ? <ActivityIndicator style={StyleSheet.absoluteFill} color={colors.muted} /> : null}
      {page === undefined ? null : (
        <Web
          key={generation}
          ref={web}
          style={[styles.fill, { backgroundColor: colors.bg, opacity: shown ? 1 : 0 }]}
          source={{ html: page, baseUrl: "about:blank" }}
          {...bridge}
          // The system threw the page away to free memory: load it again, the app's copy of the text goes back in.
          onContentProcessDidTerminate={() => web.current?.reload()}
          onRenderProcessGone={() => web.current?.reload()}
          javaScriptEnabled
          domStorageEnabled={false}
          javaScriptCanOpenWindowsAutomatically={false}
          setSupportMultipleWindows={false}
          allowFileAccess={false}
          allowFileAccessFromFileURLs={false}
          allowUniversalAccessFromFileURLs={false}
          geolocationEnabled={false}
          keyboardDisplayRequiresUserAction={false}
          hideKeyboardAccessoryView
          incognito
          cacheEnabled={false}
          thirdPartyCookiesEnabled={false}
          sharedCookiesEnabled={false}
          mixedContentMode="never"
          overScrollMode="never"
          // The editor scrolls its text inside the page. The page itself would move on iOS, into the room WebKit keeps for
          // the keyboard: a point with each letter typed at the lower edge, and the part below it would be blank.
          scrollEnabled={false}
          textZoom={100}
          webviewDebuggingEnabled={__DEV__}
        />
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  // Never without a size, however little room there is: Android then takes the focus away, and what is typed is lost.
  page: { flex: 1, minHeight: 1 },
});
