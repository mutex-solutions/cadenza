import { ScrollView, StyleSheet, Text, View } from "react-native";
import { S } from "@cadenza/strings";
import { SourceScope, useShell } from "../../app/shell";
import { FORM_MAX_WIDTH } from "../../lib/layout";
import { APPEARANCES, MONO, useTheme } from "../../theme";
import { SheetItem } from "../../ui/SheetItem";
import { AccountEmailSection } from "./AccountEmailSection";
import { DevicesSection } from "./DevicesSection";
import { MutedRequestsSection } from "./MutedRequestsSection";
import { NotificationPrefs } from "./NotificationPrefs";
import { NotificationsSection } from "./NotificationsSection";
import { ScreenBar } from "./ScreenBar";

/** Settings (plan §5.10): Appearance, Sources, Notifications and Local mode devices per source, About. */
export function SettingsScreen() {
  const { colors } = useTheme();
  const { sources, nav, appearance, setAppearance } = useShell();
  const many = (sources.list?.length ?? 0) > 1;
  return (
    <View style={{ flex: 1, backgroundColor: colors.bg }}>
      <ScreenBar title="Settings" onBack={() => nav({ type: "pop" })} />
      <ScrollView contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled">
        <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
          Appearance
        </Text>
        {APPEARANCES.map((a) => (
          <SheetItem key={a.value} kind="radio" label={a.label} checked={appearance === a.value} onPress={() => setAppearance(a.value)} />
        ))}
        <SheetItem
          label="Sources"
          hint="Your servers and the accounts you sign in to"
          onPress={() => nav({ type: "push", screen: { name: "sources" } })}
        />
        <SheetItem
          testID="show-welcome"
          label={S.onboarding.showAgain}
          onPress={() => nav({ type: "push", screen: { name: "welcome" } })}
        />
        {(sources.list ?? [])
          .filter((s) => sources.conns[s.id]?.signedIn)
          .map((s) => (
            <SourceScope key={s.id} sourceId={s.id}>
              {sources.conns[s.id]?.client ? <AccountEmailSection /> : null}
              <NotificationsSection title={many ? `Notifications · ${s.name}` : "Notifications"} />
              <NotificationPrefs />
              <MutedRequestsSection title={many ? `${S.settings.mutedRequests} · ${s.name}` : S.settings.mutedRequests} />
              <DevicesSection title={many ? `Devices · ${s.name}` : "Devices"} />
            </SourceScope>
          ))}
        <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
          About
        </Text>
        <Text style={[styles.p, { color: colors.muted }]}>
          Cadenza shows you what your coding agents made and asks you only when they need you. Made by Mutex Solutions. Apache 2.0. © Mutex
          Solutions.
        </Text>
      </ScrollView>
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { padding: 14, gap: 4, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  h: { fontFamily: MONO, fontSize: 16, fontWeight: "700", marginTop: 12 },
  p: { fontFamily: MONO, fontSize: 13 },
});
