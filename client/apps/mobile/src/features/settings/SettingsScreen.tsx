import { SettingsSyncSection } from "./SettingsSyncSection";
import { useRef, useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import * as Clipboard from "expo-clipboard";
import { TEXT_SIZES, type TextSize } from "@cadenza/tokens";
import { Text } from "../../ui/Text";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import type { Screen } from "../../lib/nav";
import { openPrivacyPolicy } from "../../lib/privacy";
import { appDetails } from "../../native/appVersion";
import { APPEARANCES, MONO, useTheme, type Appearance } from "../../theme";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Icon } from "../../ui/Icon";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { SwatchPicker } from "../../ui/SwatchPicker";
import { useTitleFocus } from "../../ui/useTitleFocus";
import { FontPicker } from "./FontPicker";
import { NewPlaceSection } from "./NewPlaceSection";
import { NotificationsRow } from "./NotificationsRow";
import { NotesSection } from "./NotesSection";
import { schemeSwatches, STYLE_SWATCHES } from "./lookOptions";
import { ScreenBar } from "./ScreenBar";

/** Settings: the phone's look and sources, then each signed-in source, and About. */
export function SettingsScreen({ at = 0 }: { at?: number }) {
  const { colors, scheme } = useTheme();
  const { sources, nav, appearance, setAppearance, look, setLook, toast } = useShell();
  const named = (list: readonly { id: string; name: string }[], id: string) => list.find((x) => x.id === id)?.name ?? id;
  const list = sources.list ?? [];
  const heading = useTitleFocus("Settings");
  const [start] = useState({ x: 0, y: at });
  const y = useRef(at);
  /** Opens a row's screen; Back returns to that row. */
  const open = (screen: Screen) => {
    nav({ type: "replace", screen: { name: "settings", at: y.current } });
    nav({ type: "push", screen });
  };
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title="" backLabel="Library" onBack={() => nav({ type: "pop" })} />
      <ScrollView
        testID="settings"
        contentContainerStyle={styles.wrap}
        keyboardShouldPersistTaps="handled"
        contentOffset={start}
        scrollEventThrottle={16}
        onScroll={(e) => {
          y.current = e.nativeEvent.contentOffset.y;
        }}
      >
        <Text ref={heading} accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
          Settings
        </Text>
        <NotificationsRow onOpen={(source) => open({ name: "source-settings", source, at: "notifications" })} />
        <SectionLabel first>This phone</SectionLabel>
        <Note>Kept on this phone. Settings sync can share it with your other phones and browsers.</Note>
        <SectionLabel>Style</SectionLabel>
        <SwatchPicker
          options={STYLE_SWATCHES}
          value={look.style}
          onChange={(style) => {
            setLook({ style });
            toast(`Style: ${named(STYLE_SWATCHES, style)}`);
          }}
          testID="style"
        />
        {look.style === "terminal" ? (
          <>
            <SectionLabel>Colours</SectionLabel>
            <SwatchPicker
              minWidth={132}
              options={schemeSwatches(scheme)}
              value={look.scheme}
              onChange={(id) => {
                setLook({ scheme: id });
                toast(`Colours: ${named(schemeSwatches(scheme), id)}`);
              }}
              testID="scheme"
            />
            <SectionLabel>Font</SectionLabel>
            <FontPicker value={look.font} onChange={(font) => setLook({ font })} />
          </>
        ) : null}
        <SectionLabel>Text size</SectionLabel>
        <Segmented<TextSize>
          label="Text size"
          options={TEXT_SIZES.map((t) => ({ value: t.id, label: t.name }))}
          value={look.textSize}
          onChange={(textSize) => setLook({ textSize })}
          testID="text-size"
        />
        <SectionLabel>Appearance</SectionLabel>
        <Segmented<Appearance> label="Appearance" options={APPEARANCES} value={appearance} onChange={setAppearance} testID="appearance" />
        <SettingsSyncSection />
        <NewPlaceSection />
        <NotesSection />

        <View style={styles.srcHead}>
          <SectionLabel>Sources</SectionLabel>
          <LinkButton
            testID="show-welcome"
            label={S.onboarding.showAgain}
            onPress={() => nav({ type: "push", screen: { name: "welcome" } })}
          />
        </View>
        <CellGroup>
          {list.map((s) => {
            const on = !!sources.conns[s.id]?.signedIn;
            const mode = sources.modes?.[s.id];
            return (
              <Cell
                key={s.id}
                testID={`source-${s.id}`}
                left={
                  <View
                    style={[
                      styles.dot,
                      on
                        ? { backgroundColor: colors.good, borderColor: colors.goodSoft }
                        : { backgroundColor: colors.lineStrong, borderColor: colors.surface },
                    ]}
                  />
                }
                title={s.name}
                sub={
                  <Text style={[styles.mono, { color: colors.muted }]}>
                    {[new URL(s.url).host, mode, on ? "" : S.account.signedOut].filter(Boolean).join(" · ")}
                  </Text>
                }
                chevron
                accessibilityLabel={`${s.name} settings`}
                onPress={() => open(on ? { name: "source-settings", source: s.id } : { name: "sources" })}
              />
            );
          })}
          <Cell icon="plus" tone="add" title={S.sources.add} sub="QR code or address" onPress={() => open({ name: "add-source" })} />
        </CellGroup>

        <Note>Tap a source for its own settings: its clients (phones, browsers, CLIs), sharing, access and notifications.</Note>

        <SectionLabel>About</SectionLabel>
        <CellGroup>
          <Cell title="Cadenza" sub="A place to read what your agents make, and answer when they ask." />
          <Cell
            title="Version"
            sub={appDetails()}
            testID="app-version"
            accessibilityLabel={`Copy version: ${appDetails()}`}
            right={<Icon name="copy" size={18} color={colors.muted} />}
            onPress={() => void Clipboard.setStringAsync(`Cadenza ${appDetails()}`).then(() => toast(S.toast.copied))}
          />
          <Cell title="Made by" sub="Mutex Solutions" />
          <Cell title="Licence" sub="Open source, Apache 2.0" />
          <Cell
            testID="licences"
            title="Open-source licences"
            sub="The software and fonts in Cadenza"
            chevron
            onPress={() => open({ name: "licences" })}
          />
          <Cell testID="privacy-policy" title={S.privacyPolicy} sub="Opens in the browser" chevron onPress={openPrivacyPolicy} />
        </CellGroup>
        <Note>© 2026 Mutex Solutions</Note>
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingHorizontal: 16, paddingBottom: 48, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  h1: { fontFamily: MONO, fontSize: 34, lineHeight: 40, fontWeight: "700", letterSpacing: -0.68, marginTop: 4, marginBottom: 8 },
  srcHead: { flexDirection: "row", flexWrap: "wrap", columnGap: 12, alignItems: "flex-end", justifyContent: "space-between" },
  dot: { width: 14, height: 14, borderRadius: 7, borderWidth: 3 },
  mono: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
});
