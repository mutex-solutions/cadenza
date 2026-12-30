/** One source's Keys for agents. Loaded only for a source that offers it, with its words and what seals a key. */
import { useEffect, useState } from "react";
import { BackHandler, ScrollView, StyleSheet, View } from "react-native";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { useTheme } from "../../theme";
import { AboveKeyboard } from "../../ui/AboveKeyboard";
import { EdgeSwipe } from "../../ui/EdgeSwipe";
import { Segmented } from "../../ui/Segmented";
import { ScreenBar } from "../settings/ScreenBar";
import { KeyComputers } from "./KeyComputers";
import { KeyList } from "./KeyList";
import { KeyRequest } from "./KeyRequest";
import { useFront } from "./useFront";

export { LibraryKeys } from "./LibraryKeys";
export const title: string = agentKeys.title;

type Tab = keyof typeof agentKeys.tabs;
const TABS = (["use", "requests", "computers"] as const).map((value) => ({ value, label: agentKeys.tabs[value] }));

/** A list, or one thing in it, which stands in its place until Back. */
interface Place {
  tab: Tab;
  request?: string;
  machine?: string;
  compare?: boolean;
}

function firstPlaces(machine?: string, request?: string): Place[] {
  if (request) return [{ tab: "requests" }, { tab: "requests", request }];
  if (machine) return [{ tab: "computers" }, { tab: "computers", machine }];
  return [{ tab: "use" }];
}

/** machine: open the computers at this one. request: a tapped notification or a row of the library is about this one. */
export function KeySettings({ machine, request, onBack }: { machine?: string; request?: string; onBack: () => void }) {
  const { colors } = useTheme();
  const front = useFront();
  const [tight, setTight] = useState(false);
  const [places, setPlaces] = useState(() => firstPlaces(machine, request));
  const at = places[places.length - 1] ?? { tab: "use" as const };
  const deep = places.length > 1;
  const open = (place: Place) => setPlaces((all) => [...all, place]);
  const back = () => (deep ? setPlaces((all) => all.slice(0, -1)) : onBack());
  // Android's Back goes the same way as the one on the screen. The app itself listens for it at the first list.
  useEffect(() => {
    if (!deep) return;
    const sub = BackHandler.addEventListener("hardwareBackPress", () => {
      setPlaces((all) => (all.length > 1 ? all.slice(0, -1) : all));
      return true;
    });
    return () => sub.remove();
  }, [deep]);
  const list = !at.request && !at.machine;
  const before = places[places.length - 2];
  return (
    <View testID="agent-keys" style={[styles.fill, { backgroundColor: colors.bg }]}>
      <ScreenBar
        title={tight ? "" : agentKeys.title}
        backLabel={before && !before.request ? agentKeys.tabs[before.tab] : undefined}
        onBack={back}
      />
      <AboveKeyboard>
        <ScrollView
          // Each thing starts at its top.
          key={`${at.request ?? ""}/${at.machine ?? ""}`}
          testID="agent-keys-scroll"
          keyboardShouldPersistTaps="handled"
          contentContainerStyle={styles.wrap}
        >
          {list ? <Segmented label={agentKeys.show} options={TABS} value={at.tab} onChange={(tab) => setPlaces([{ tab }])} /> : null}
          {at.request ? (
            <KeyRequest id={at.request} onComputer={(id, compare) => open({ tab: "computers", machine: id, compare })} onTight={setTight} />
          ) : at.tab === "computers" ? (
            <KeyComputers
              machine={at.machine}
              compare={at.compare}
              onOpen={(id) => open({ tab: "computers", machine: id })}
              onDone={back}
            />
          ) : (
            <KeyList key={at.tab} use={at.tab === "use"} onOpen={(id) => open({ tab: at.tab, request: id })} />
          )}
        </ScrollView>
      </AboveKeyboard>
      <EdgeSwipe onSwipe={back} />
      {/* Over the page and not instead of it: a password manager opens in front of the app, and fills the fields that are still there. */}
      {front ? null : <View testID="key-cover" style={[styles.cover, { backgroundColor: colors.bg }]} />}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  wrap: { padding: 16, gap: 14, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  cover: { position: "absolute", left: 0, right: 0, top: 0, bottom: 0 },
});
