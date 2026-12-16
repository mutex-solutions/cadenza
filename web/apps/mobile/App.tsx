import { useCallback, useEffect, useMemo, useReducer, useRef, useState } from "react";
import { BackHandler, View } from "react-native";
import { SafeAreaProvider, SafeAreaView } from "react-native-safe-area-context";
import { StatusBar } from "expo-status-bar";
import { Home } from "./src/app/Home";
import { ShellContext, useShell, type Shell } from "./src/app/shell";
import { useIncoming } from "./src/app/useIncoming";
import { useLinkOpener } from "./src/app/useLinkOpener";
import { useSources } from "./src/app/useSources";
import { SettingsScreen } from "./src/features/settings/SettingsScreen";
import { SignInScreen } from "./src/features/sources/SignInScreen";
import { SourcesScreen } from "./src/features/sources/SourcesScreen";
import type { PendingUpload } from "./src/features/upload/UploadSheet";
import { navReducer } from "./src/lib/nav";
import { createSourceStore } from "./src/lib/sourceStore";
import { useAppearance } from "./src/native/appearance";
import { secureStore } from "./src/native/secureStore";
import { AppearanceContext, useTheme } from "./src/theme";
import { Toast } from "./src/ui/Toast";

const sourceStore = createSourceStore(secureStore);

/** How long a message stays at the bottom. */
const TOAST_MS = 5000;

export default function App() {
  const [appearance, setAppearance] = useAppearance();
  return (
    <SafeAreaProvider>
      <AppearanceContext.Provider value={appearance}>
        <ShellProvider appearance={appearance} setAppearance={setAppearance} />
      </AppearanceContext.Provider>
    </SafeAreaProvider>
  );
}

function ShellProvider(props: Pick<Shell, "appearance" | "setAppearance">) {
  const { colors, scheme } = useTheme();
  const sources = useSources(sourceStore);
  const [stack, nav] = useReducer(navReducer, [{ name: "library" }]);
  const [toast, setToast] = useState<{ text: string; undo?: () => void } | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const showToast = useCallback((text: string, undo?: () => void) => {
    if (timer.current) clearTimeout(timer.current);
    setToast({ text, undo });
    timer.current = setTimeout(() => setToast(null), TOAST_MS);
  }, []);
  const shell = useMemo<Shell>(
    () => ({ sources, store: sourceStore, nav, appearance: props.appearance, setAppearance: props.setAppearance, toast: showToast }),
    [sources, props.appearance, props.setAppearance, showToast],
  );

  useEffect(() => {
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      if (stack.length <= 1) return false;
      nav({ type: "pop" });
      return true;
    });
    return () => sub.remove();
  }, [stack.length]);

  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: colors.bg }}>
      <StatusBar style={scheme === "dark" ? "light" : "dark"} />
      <ShellContext.Provider value={shell}>
        {sources.list === undefined ? <View style={{ flex: 1 }} /> : <Screens stack={stack} />}
      </ShellContext.Provider>
      {toast ? (
        <Toast
          text={toast.text}
          onUndo={
            toast.undo
              ? () => {
                  toast.undo?.();
                  setToast(null);
                }
              : undefined
          }
        />
      ) : null}
    </SafeAreaView>
  );
}

function Screens(props: { stack: ReturnType<typeof navReducer> }) {
  const { sources, nav, toast } = useShell();
  const [upload, setUpload] = useState<PendingUpload | null>(null);
  const links = useLinkOpener();
  const list = sources.list ?? [];
  useIncoming(list.length > 0, {
    onLink: (t) => void links.open(t),
    onFiles: (files) => setUpload({ files }),
    onNotification: (t) => {
      const s = t.origin ? list.find((x) => new URL(x.url).origin === t.origin) : list[0];
      if (!s) return;
      if (t.shared) nav({ type: "reset", screen: { name: "library" } });
      else if (t.id) nav({ type: "open", source: s.id, id: t.id });
    },
  });

  // eslint-disable-next-line @typescript-eslint/no-non-null-assertion -- the stack always holds the first screen
  const top = props.stack[props.stack.length - 1]!;
  const addSource = async (url: string, token: Parameters<typeof sources.add>[1]) => {
    const s = await sources.add(url, token);
    toast(`Signed in to ${s.name}`);
    if (top.name === "add-source") nav({ type: "pop" });
  };
  if (list.length === 0) return <SignInScreen first onDone={addSource} />;
  switch (top.name) {
    case "settings":
      return <SettingsScreen />;
    case "sources":
      return <SourcesScreen onAdd={(url) => nav({ type: "push", screen: { name: "add-source", url } })} />;
    case "add-source":
      return <SignInScreen first={false} initialUrl={top.url} onDone={addSource} onCancel={() => nav({ type: "pop" })} />;
    case "artifact":
      return <Home open={{ source: top.source, id: top.id }} upload={upload} setUpload={setUpload} />;
    case "library":
      return <Home open={null} upload={upload} setUpload={setUpload} />;
  }
}
