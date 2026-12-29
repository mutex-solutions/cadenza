import { useCallback, useEffect, useLayoutEffect, useMemo, useReducer, useRef, useState, type ReactNode } from "react";
import { BackHandler, StyleSheet, View } from "react-native";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { StatusBar } from "expo-status-bar";
import * as WebBrowser from "expo-web-browser";
import { heldBack, forgetSource, newestOnly } from "@cadenza/app-state";
import { askKeys } from "@cadenza/app-state/keys/switch";
import { Home } from "./src/app/Home";
import { ScreenBoundary } from "./src/app/ScreenBoundary";
import { ShellContext, SourceScope, useShell, type Shell } from "./src/app/shell";
import { useAppBadge } from "./src/app/useAppBadge";
import { useForgetPeople } from "./src/app/useForgetPeople";
import { useIncoming } from "./src/app/useIncoming";
import { addSourceUrl } from "./src/app/addSourceLink";
import { useInstallCheck } from "./src/app/useInstallCheck";
import { useLinkOpener } from "./src/app/useLinkOpener";
import { phoneRecent } from "./src/app/recent";
import { useArrivals } from "./src/app/useArrivals";
import { useAddSource } from "./src/app/useAddSource";
import { publishers } from "./src/app/useAlso";
import { useKeptWords } from "./src/app/useKeptWords";
import { useSaveUnsaved } from "./src/app/useSaveUnsaved";
import { useNotifyAsk } from "./src/app/useNotifyAsk";
import { useOwedSignOuts } from "./src/app/useOwedSignOuts";
import { useSources } from "./src/app/useSources";
import { useToast } from "./src/app/useToast";
import { useWelcomeChoice } from "./src/app/useWelcomeChoice";
import { useNoteOutbox } from "./src/features/note/useNoteOutbox";
import { CanvasPage } from "./src/features/canvas/CanvasPage";
import { KeysScreen } from "./src/features/keys/KeysScreen";
import { screenOfKeyTap } from "./src/features/keys/push";
import { LicencesScreen } from "./src/features/settings/LicencesScreen";
import { PhonePage } from "./src/features/settings/PhonePage";
import { SourcePageScreen } from "./src/features/settings/SourcePageScreen";
import { SourceScreen } from "./src/features/settings/SourceScreen";
import { YourNameScreen } from "./src/features/names/YourNameScreen";
import { NotificationsScreen } from "./src/features/settings/notifications/NotificationsScreen";
import { SettingsScreen } from "./src/features/settings/SettingsScreen";
import { DoorScreen } from "./src/features/links/DoorScreen";
import { SharedCopyScreen } from "./src/features/shared/SharedCopyScreen";
import { SignInScreen } from "./src/features/sources/SignInScreen";
import { somethingWaits } from "./src/features/sources/waitingHere";
import type { PendingUpload } from "./src/features/upload/UploadSheet";
import { findNotificationSource, isOf, navReducer, type NavAction, type Screen } from "./src/lib/nav";
import { placeOn } from "./src/lib/readingPlace";
import { relayServerOf } from "./src/lib/pushRegistration";
import { devicesOf } from "./src/lib/sourceStore";
import { useAppearance, useLook } from "./src/native/appearance";
import { useSettingsSync } from "./src/app/useSettingsSync";
import { sourceDisk } from "./src/native/disk";
import { forgetPlace } from "./src/native/newPlace";
import { installMarker } from "./src/native/installMarker";
import { secureStore } from "./src/native/secureStore";
import { sourceStore } from "./src/native/sourceStore";
import { S } from "@cadenza/strings";
import { TEXT_SIZES } from "@cadenza/tokens";
import { lookFamilies } from "./src/lib/monoFont";
import { AppearanceContext, LookContext, useTheme } from "./src/theme";
import { TypeContext } from "./src/ui/Text";
import { AboveKeyboard } from "./src/ui/AboveKeyboard";
import { EdgeSwipe } from "./src/ui/EdgeSwipe";
import { Toast } from "./src/ui/Toast";

/** How long a tapped notification waits for sources to say which relay server they use. */
const RELAY_ASK_MS = 4000;

export default function App() {
  // A reinstall on iOS finds the old install's Keychain: clear it before anything reads it.
  const checked = useInstallCheck(secureStore, installMarker);
  return checked ? <Checked /> : null;
}

function Checked() {
  const [appearance, setAppearance] = useAppearance();
  const [look, setLook] = useLook();
  const type = useMemo(
    () => ({ scale: TEXT_SIZES.find((t) => t.id === look.textSize)?.scale ?? 1, ...lookFamilies(look.style, look.font) }),
    [look.textSize, look.style, look.font],
  );
  return (
    <SafeAreaProvider>
      <AppearanceContext.Provider value={appearance}>
        <LookContext.Provider value={look}>
          <TypeContext.Provider value={type}>
            <ShellProvider appearance={appearance} setAppearance={setAppearance} look={look} setLook={setLook} />
          </TypeContext.Provider>
        </LookContext.Provider>
      </AppearanceContext.Provider>
    </SafeAreaProvider>
  );
}

function ShellProvider(props: Pick<Shell, "appearance" | "setAppearance" | "look" | "setLook">) {
  const { colors, scheme } = useTheme();
  const [stack, go] = useReducer(navReducer, [{ name: "library" }]);
  // A note with words that are nowhere else is asked first. A source that is gone takes its screens along, and an offer waits for nobody.
  const nav = useCallback((a: NavAction) => {
    if (a.type === "gone" || a.type === "offer" || !heldBack(() => go(a))) go(a);
  }, []);
  // Incoming links, pasted links and sign-in returns compete for the same screen.
  const [beginLink] = useState(newestOnly);
  useLayoutEffect(() => () => void beginLink(), [beginLink, stack]);
  // Made after the install check, which may wipe the store it reads.
  const [recent] = useState(() => phoneRecent(secureStore));
  const { toast, show: showToast, news } = useToast();
  const onScreen = useRef(stack);
  onScreen.current = stack;
  const [heard] = useState(() => ({
    recent,
    removed: (id: string, elsewhere?: string) => {
      forgetSource(recent, id);
      void forgetPlace(id);
      // Its page closes under the person: say why.
      if (elsewhere && onScreen.current.some((s) => isOf(s, id))) news(S.sources.goneHere(elsewhere));
      nav({ type: "gone", source: id });
    },
    waits: somethingWaits,
    kept: (name: string, id: string) =>
      news(S.sources.keptHere(name), () => nav({ type: "push", screen: { name: "source-settings", source: id } })),
  }));
  const sources = useSources(sourceStore, sourceDisk, heard);
  const wordsBack = useKeptWords(secureStore, sources.list);
  const [later, chooseLater] = useWelcomeChoice();
  const [updateHidden, setUpdateHidden] = useState(false);
  const settingsSync = useSettingsSync({ ...props, sources, ready: wordsBack });
  useForgetPeople(sourceStore, sources.conns, recent);
  useSaveUnsaved(wordsBack, sources.conns, showToast);
  useOwedSignOuts(
    sourceStore,
    Object.values(sources.conns)
      .filter((c) => c.signedIn)
      .map((c) => c.source.id)
      .join(" "),
  );
  useNoteOutbox(sources.conns);
  const notify = useNotifyAsk(sources, sourceStore, showToast);
  const shell = useMemo<Shell>(
    () => ({
      sources,
      store: sourceStore,
      beginLink,
      nav,
      appearance: props.appearance,
      setAppearance: props.setAppearance,
      look: props.look,
      setLook: props.setLook,
      toast: showToast,
      news,
      dismissUpdate: updateHidden ? undefined : () => setUpdateHidden(true),
      settingsSync,
      notify,
      recent,
    }),
    [
      sources,
      beginLink,
      nav,
      props.appearance,
      props.setAppearance,
      props.look,
      props.setLook,
      showToast,
      news,
      updateHidden,
      settingsSync,
      notify,
      recent,
    ],
  );

  useEffect(() => {
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      if (stack.length <= 1) return false;
      nav({ type: "pop" });
      return true;
    });
    return () => sub.remove();
  }, [nav, stack.length]);

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
      <StatusBar style={scheme === "dark" ? "light" : "dark"} />
      <ShellContext.Provider value={shell}>
        {sources.list === undefined || !wordsBack || later === undefined ? (
          <View style={{ flex: 1 }} />
        ) : (
          <ScreenBoundary>
            <Screens stack={stack} later={later} onLater={chooseLater} />
          </ScreenBoundary>
        )}
      </ShellContext.Provider>
      {toast ? <Toast text={toast.text} onUndo={toast.undo} onOpen={toast.open} onClose={toast.close} /> : null}
    </SafeAreaView>
  );
}

interface ScreensProps {
  stack: Screen[];
  later: boolean;
  onLater: () => void;
}

function Screens(props: ScreensProps) {
  const { sources, nav, toast } = useShell();
  /** The sources as they are when an answer comes. */
  const latest = useRef(sources);
  latest.current = sources;
  const [upload, setUpload] = useState<PendingUpload | null>(null);
  const links = useLinkOpener();
  useArrivals((link) => void links.open(link));
  const list = sources.list ?? [];
  const onBadge = useAppBadge(sources.conns, sources.library, sourceStore);
  useIncoming(
    { links: true, sources: list.length > 0 },
    {
      onLink: (t) => {
        // A QR code from a server's Settings (cadenza://add-source?url=…) opens Add a source with its address.
        const add = addSourceUrl(t);
        if (add) nav({ type: "push", screen: { name: "add-source", url: add } });
        else void links.open(t);
      },
      onFiles: (files) => setUpload({ files }),
      onShareProblem: (message) => toast(message),
      onBadge,
      onNotification: (t) => {
        if (t.settings) {
          // The library underneath, as for an artifact, so that Back leads there.
          nav({ type: "reset", screen: { name: "library" } });
          nav({ type: "push", screen: { name: "settings" } });
          return;
        }
        // Who is signed out of a source is asked for no key of it.
        // The sign-ins as they were at the tap.
        const tapped = { ...latest.current.conns };
        const from = t.key ? list.filter((s) => tapped[s.id]?.signedIn) : list;
        void findNotificationSource(from, t, {
          saved: (s) => sourceStore.getDevice(s.id),
          ask: async (s) => {
            const conn = sources.conns[s.id];
            if (!conn) return undefined;
            return relayServerOf(conn.client, devicesOf(sourceStore, s.id));
          },
          patience: () => new Promise((done) => setTimeout(done, RELAY_ASK_MS)),
        }).then((s) => {
          if (!s) return;
          if (t.key) {
            const conn = tapped[s.id];
            // Not when the person signed out, or in again, while its source was found or asked.
            const still = () => latest.current.conns[s.id] === conn;
            if (!conn || !still()) return;
            const request = t.key;
            void askKeys(conn.client).then(() => {
              const screen = still() && screenOfKeyTap(s, conn.client, request);
              if (screen) nav({ type: "push", screen });
            });
          } else if (t.shared) void WebBrowser.openBrowserAsync(new URL("/shared", s.url).toString());
          else if (t.id) nav({ type: "open", source: s.id, id: t.id });
        });
      },
    },
  );

  // eslint-disable-next-line @typescript-eslint/no-non-null-assertion -- the stack always holds the first screen
  const top = props.stack[props.stack.length - 1]!;
  // A saved artifact that can't be drawn would fail the same way again: Try again asks the source for it first.
  const reload = top.name === "artifact" ? () => sources.conns[top.source]?.sync.refreshThread(top.id) : undefined;
  // One that fails to draw leaves the others, and what links and notifications open, working.
  return (
    <ScreenBoundary at={top} reload={reload} onBack={props.stack.length > 1 ? () => nav({ type: "pop" }) : undefined}>
      <TopScreen {...props} top={top} upload={upload} setUpload={setUpload} />
    </ScreenBoundary>
  );
}

/** The screen on top of the stack, or the Welcome before the first source. */
function TopScreen(props: ScreensProps & { top: Screen; upload: PendingUpload | null; setUpload: (upload: PendingUpload | null) => void }) {
  const { sources, nav } = useShell();
  const { top, upload, setUpload } = props;
  const list = sources.list ?? [];
  const canPublish = publishers(sources).map((c) => c.source.name);
  const addSource = useAddSource(top);
  // First run: the Welcome, until a source is added or the person chooses Not now.
  // A link that opened the app pushes its own screen over it.
  if (list.length === 0 && !props.later && top.name !== "add-source" && top.name !== "welcome") {
    return <SignInScreen welcome onDone={addSource} onLater={props.onLater} />;
  }
  const swipeBack = (screen: ReactNode) =>
    props.stack.length > 1 ? (
      <View style={styles.fill}>
        {screen}
        <EdgeSwipe onSwipe={() => nav({ type: "pop" })} />
      </View>
    ) : (
      screen
    );
  switch (top.name) {
    case "settings":
      return swipeBack(<SettingsScreen at={top.at} />);
    case "licences":
      return swipeBack(<LicencesScreen />);
    case "source-settings":
      return swipeBack(<SourceScreen sourceId={top.source} />);
    case "source-setting":
      return swipeBack(<SourcePageScreen key={`${top.source}/${top.page}`} sourceId={top.source} page={top.page} />);
    case "setting":
      return swipeBack(<PhonePage page={top.page} />);
    case "notifications":
      return swipeBack(<NotificationsScreen />);
    case "agent-keys": {
      const conn = sources.conns[top.source];
      return swipeBack(
        <SourceScope sourceId={top.source}>
          <KeysScreen
            // The same request may be open twice: each closes by itself.
            key={`${props.stack.length}/${top.source}/${top.request ?? ""}`}
            machine={top.machine}
            request={top.request}
            signedOut={!conn?.signedIn || conn.client !== top.client}
            onBack={() => nav({ type: "pop" })}
          />
        </SourceScope>,
      );
    }
    case "add-source":
      return swipeBack(
        <SignInScreen
          start={top.url ? { url: top.url, trusted: !!top.trusted } : undefined}
          publishers={canPublish}
          onDone={addSource}
          onCancel={() => nav({ type: "pop" })}
        />,
      );
    case "your-name":
      return swipeBack(
        <SourceScope sourceId={top.source}>
          <YourNameScreen people={top.people} owner={top.owner} onDone={() => nav({ type: "pop" })} />
        </SourceScope>,
      );
    case "shared-copy":
      return swipeBack(
        <SourceScope sourceId={top.source}>
          <SharedCopyScreen key={`${top.source}/${top.slug}`} slug={top.slug} place={top.place} onBack={() => nav({ type: "pop" })} />
        </SourceScope>,
      );
    case "share-door":
      return swipeBack(
        <SourceScope sourceId={top.source}>
          <DoorScreen key={top.token} origin={top.origin} token={top.token} onBack={() => nav({ type: "pop" })} />
        </SourceScope>,
      );
    case "canvas":
      return <CanvasPage source={top.source} artifactId={top.id} draftId={top.draft} noteKey={top.note} />;
    case "welcome":
      return (
        <SignInScreen
          welcome
          hostedOffBy={sources.hostedOffBy?.name}
          publishers={canPublish}
          onDone={addSource}
          onLater={() => nav({ type: "pop" })}
        />
      );
    case "artifact":
      return (
        <AboveKeyboard>
          <Home
            open={{ source: top.source, id: top.id, at: top.at, version: top.version, place: placeOn(top) }}
            upload={upload}
            setUpload={setUpload}
          />
        </AboveKeyboard>
      );
    case "library":
      return (
        <AboveKeyboard>
          <Home open={null} upload={upload} setUpload={setUpload} />
        </AboveKeyboard>
      );
  }
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
});
