import { useState } from "react";
import { FONT_PAIRS, SCHEMES } from "@cadenza/tokens";
import { APPEARANCES, MONO, useTheme, type Appearance, type LookPrefs } from "../../theme";
import { StyleSheet, View } from "react-native";
import { FONT_FAMILIES } from "../../lib/monoFont";
import { Cell } from "../../ui/Cell";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";
import { Segmented } from "../../ui/Segmented";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";

/**
 * The library's ⋯ menu (plan §5.5): Settings, Sources, the sidebar on wide
 * screens, and Theme, which opens in place as a sub-page with Back.
 */
export function LibraryMenuSheet(props: {
  visible: boolean;
  onClose: () => void;
  appearance: Appearance;
  onAppearance: (a: Appearance) => void;
  look: LookPrefs;
  /** Picking colours here switches the style to Terminal, the one that takes them. */
  onLook: (l: Partial<LookPrefs>) => void;
  onSettings: () => void;
  onSources: () => void;
  /** The sources, as the mock's menu lists them: name, address · mode, signed in or not. */
  sources?: { id: string; name: string; sub: string; signedIn: boolean }[];
  onAddSource?: () => void;
  onSignIn?: (id: string) => void;
  onPair?: () => void;
  /** Shows only what you archived (round 1 #30: archive had no list). */
  onArchived?: () => void;
  sidebar?: { shown: boolean; toggle: () => void };
}) {
  const [theme, setTheme] = useState(false);
  const { scheme, colors } = useTheme();
  const terminal = props.look.style === "terminal";
  const schemeName = SCHEMES.find((x) => x.id === props.look.scheme)?.[scheme].name;
  const close = () => {
    setTheme(false);
    props.onClose();
  };
  const run = (f: () => void) => () => {
    close();
    f();
  };
  if (theme) {
    return (
      <Sheet visible={props.visible} title="Theme" onClose={close}>
        <CellGroup>
          <SheetItem icon="back" label="Back" onPress={() => setTheme(false)} />
        </CellGroup>
        <CellGroup>
          {/* The mock's `.cell.appear`: the label, then the segmented control on its own line. */}
          <View style={styles.appear}>
            <View style={styles.appearHead}>
              <Icon name="sun" size={20} color={colors.text2} />
              <Text style={[styles.appearText, { color: colors.text }]}>Appearance</Text>
            </View>
            <View style={styles.appearSeg}>
              <Segmented<Appearance> label="Appearance" options={APPEARANCES} value={props.appearance} onChange={props.onAppearance} />
            </View>
          </View>
        </CellGroup>
        <CellGroup>
          {SCHEMES.map((x) => {
            const c = x[scheme].colors;
            return (
              <Cell
                key={x.id}
                role="radio"
                left={
                  <View style={styles.sw}>
                    {[scheme === "dark" ? c.sheet : c.bg, c.pencil, c.a1, c.a2, c.a3].map((v, i) => (
                      <View key={i} style={[styles.swi, { backgroundColor: v }]} />
                    ))}
                  </View>
                }
                title={x[scheme].name}
                checked={terminal && props.look.scheme === x.id}
                onPress={() => props.onLook({ style: "terminal", scheme: x.id })}
                testID={`theme-${x.id}`}
              />
            );
          })}
        </CellGroup>
        <CellGroup>
          {FONT_PAIRS.map((f) => (
            <Cell
              key={f.id}
              role="radio"
              left={<Text style={[styles.aa, { color: colors.text, fontFamily: FONT_FAMILIES[f.id].mono }]}>Aa</Text>}
              title={f.name}
              checked={props.look.font === f.id}
              onPress={() => props.look.font !== f.id && props.onLook({ font: f.id })}
              testID={`theme-font-${f.id}`}
            />
          ))}
        </CellGroup>
      </Sheet>
    );
  }
  return (
    <Sheet visible={props.visible} title="Cadenza" onClose={close} testID="library-menu">
      {props.sources ? (
        <CellGroup testID="menu-sources">
          {props.sources.map((x) => (
            <Cell
              key={x.id}
              left={
                <View
                  style={[
                    styles.dot,
                    x.signedIn
                      ? { backgroundColor: colors.good, borderColor: colors.goodSoft }
                      : { backgroundColor: colors.lineStrong, borderColor: colors.surface },
                  ]}
                />
              }
              title={x.name}
              sub={x.sub}
              right={x.signedIn ? undefined : <LinkButton label="Sign in" onPress={run(() => props.onSignIn?.(x.id))} />}
              onPress={run(props.onSources)}
            />
          ))}
          {props.onAddSource ? <Cell icon="plus" tone="add" title="Add a source" onPress={run(props.onAddSource)} /> : null}
        </CellGroup>
      ) : (
        <CellGroup>
          <SheetItem icon="server" label="Sources" hint="Your servers and the accounts you sign in to" onPress={run(props.onSources)} />
        </CellGroup>
      )}
      <CellGroup>
        {props.onPair ? <SheetItem icon="plus" label="Pair a CLI" onPress={run(props.onPair)} testID="menu-pair" /> : null}
        {props.onArchived ? <SheetItem icon="funnel" label="Archived" onPress={run(props.onArchived)} testID="menu-archived" /> : null}
        <SheetItem icon="gear" label="Settings" onPress={run(props.onSettings)} testID="menu-settings" />
        {props.sidebar ? (
          <SheetItem icon="panel" label={props.sidebar.shown ? "Hide sidebar" : "Show sidebar"} onPress={run(props.sidebar.toggle)} />
        ) : null}
        <SheetItem
          icon="sun"
          label="Theme"
          hint={[
            terminal ? schemeName : "Style in Settings",
            FONT_PAIRS.find((f) => f.id === props.look.font)?.name.split(" ")[0],
            APPEARANCES.find((a) => a.value === props.appearance)?.label,
          ].join(" · ")}
          onPress={() => setTheme(true)}
        />
      </CellGroup>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  appear: { paddingVertical: 12, paddingHorizontal: 16, gap: 10 },
  appearHead: { flexDirection: "row", alignItems: "center", gap: 12 },
  appearText: { fontFamily: MONO, fontSize: 16 },
  appearSeg: { alignSelf: "stretch" },
  sw: { flexDirection: "row", width: 52, height: 14, borderRadius: 4, overflow: "hidden" },
  swi: { flex: 1 },
  dot: { width: 14, height: 14, borderRadius: 7, borderWidth: 3 },
  aa: { width: 34, fontSize: 16, fontWeight: "600" },
});
