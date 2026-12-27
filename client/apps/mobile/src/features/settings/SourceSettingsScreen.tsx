import { useEffect, useRef, type ComponentRef } from "react";
import { ScrollView, StyleSheet, View, type LayoutChangeEvent, type Text as NativeText } from "react-native";
import { SourceScope, useShell } from "../../app/shell";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { moveReader, useTitleFocus } from "../../ui/useTitleFocus";
import { ScreenBar } from "./ScreenBar";
import { SourceSettings } from "./SourceSettings";

/**
 * Opens the page at its notifications. The sections above load one by one and push them down, so the page follows until
 * the person touches it.
 */
function useNotificationsPlace(wanted: boolean) {
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  const title = useRef<ComponentRef<typeof NativeText>>(null);
  const y = useRef<number | null>(null);
  const following = useRef(wanted);
  const follow = () => {
    if (following.current && y.current !== null) scroll.current?.scrollTo({ y: y.current, animated: false });
  };
  useEffect(() => {
    // The page's title is out of sight here: a screen reader starts at the section instead.
    if (wanted) moveReader(() => title.current);
  }, [wanted]);
  return {
    list: {
      ref: scroll,
      // The page may only now be long enough to scroll that far.
      onContentSizeChange: follow,
      onTouchStart: () => {
        following.current = false;
      },
    },
    section: {
      titleRef: title,
      onLayout: (e: LayoutChangeEvent) => {
        y.current = e.nativeEvent.layout.y;
        follow();
      },
    },
  };
}

/** One source's own settings, with nothing from other sources mixed in. at: the part it opens at. */
export function SourceSettingsScreen({ sourceId, at }: { sourceId: string; at?: "notifications" }) {
  const { colors } = useTheme();
  const { sources, nav } = useShell();
  const conn = sources.conns[sourceId];
  const name = conn?.source.name ?? sourceId;
  const heading = useTitleFocus(at ? "" : name);
  const place = useNotificationsPlace(at === "notifications");
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title="" backLabel="Settings" onBack={() => nav({ type: "pop" })} />
      <ScrollView {...place.list} testID="source-settings" contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        <Text ref={heading} accessibilityRole="header" style={[styles.h1, { color: colors.text }]}>
          {name}
        </Text>
        {conn ? <Text style={[styles.sub, { color: colors.muted }]}>{new URL(conn.source.url).host}</Text> : null}
        {conn?.signedIn ? (
          <SourceScope sourceId={sourceId}>
            <SourceSettings name={name} many={false} notifications={place.section} hasClient={!!conn.client} />
          </SourceScope>
        ) : (
          <Text style={[styles.sub, { color: colors.muted }]}>Sign in to this source to see its settings.</Text>
        )}
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingHorizontal: 16, paddingBottom: 48, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  h1: { fontFamily: MONO, fontSize: 30, lineHeight: 36, fontWeight: "700", letterSpacing: -0.6, marginTop: 4 },
  sub: { fontFamily: MONO, fontSize: 13, lineHeight: 18, marginBottom: 8 },
});
