import type { ComponentProps, ReactNode } from "react";
import { Pressable, ScrollView, StyleSheet, View } from "react-native";
import { S } from "@cadenza/strings";
import { FORM_MAX_WIDTH } from "../lib/layout";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { Text } from "./Text";
import { Title } from "./Title";
import { useTextScale } from "./useLargeText";
import { useTitleFocus } from "./useTitleFocus";

/** The bar of a page of the settings: Back and the page's name. */
export function SettingBar(props: { title: string; about?: string; onBack: () => void }) {
  const { colors } = useTheme();
  const heading = useTitleFocus(props.about ?? props.title);
  const scale = useTextScale();
  return (
    <View style={styles.bar}>
      <Pressable
        testID="back"
        accessibilityRole="button"
        accessibilityLabel={S.phoneSettings.back}
        onPress={props.onBack}
        style={({ pressed }) => [styles.back, { opacity: pressed ? 0.6 : 1 }]}
      >
        <Icon name="back" size={24 * Math.min(scale, 1.5)} color={colors.text} />
      </Pressable>
      <Text ref={heading} accessibilityRole="header" maxFontSizeMultiplier={1.55} style={[styles.title, { color: colors.text }]}>
        {props.title}
      </Text>
    </View>
  );
}

/** A page of the settings: Back and its name in the bar, and what scrolls under it. */
export function SettingPage(props: {
  title: string;
  /** What the page is about when its title can change under the reader, such as a server's name. */
  about?: string;
  onBack: () => void;
  scroll?: ComponentProps<typeof ScrollView>;
  children: ReactNode;
  testID: string;
}) {
  const { colors } = useTheme();
  return (
    <View style={[styles.page, { backgroundColor: colors.bg }]}>
      <SettingBar title={props.title} about={props.about} onBack={props.onBack} />
      <ScrollView testID={props.testID} contentContainerStyle={styles.wrap} keyboardShouldPersistTaps="handled" {...props.scroll}>
        {props.children}
      </ScrollView>
    </View>
  );
}

/** The name of a group on a page of the settings. */
export function SettingLabel(props: { children: string; first?: boolean }) {
  const { colors } = useTheme();
  return (
    <Title accessibilityRole="header" style={[styles.label, props.first && styles.first, { color: colors.muted }]}>
      {props.children}
    </Title>
  );
}

/** The room between two groups without a name. */
export function Gap() {
  return <View style={styles.gap} />;
}

const styles = StyleSheet.create({
  page: { flex: 1 },
  bar: { flexDirection: "row", alignItems: "center", minHeight: 52, paddingHorizontal: 6 },
  back: { minWidth: 44, minHeight: 44, alignItems: "center", justifyContent: "center" },
  title: { flex: 1, fontFamily: MONO, fontSize: 18, lineHeight: 23, fontWeight: "700", marginLeft: 2 },
  wrap: { paddingHorizontal: 16, paddingTop: 6, paddingBottom: 12, width: "100%", maxWidth: FORM_MAX_WIDTH, alignSelf: "center" },
  label: { fontFamily: MONO, fontSize: 13, lineHeight: 20, fontWeight: "500", marginTop: 20, marginBottom: 8, marginHorizontal: 4 },
  first: { marginTop: 6 },
  gap: { height: 18 },
});
