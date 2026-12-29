import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { LiveText } from "../../ui/spoken";
import { Title } from "../../ui/Title";

/** In place of an artifact that isn't saved on this phone while its source is out of reach. */
export function UnreachedHead({ title, sourceName }: { title?: string; sourceName?: string }) {
  const { colors } = useTheme();
  return (
    <View testID="artifact-unreached" style={styles.head}>
      {title ? (
        <Title accessibilityRole="header" style={[styles.title, { color: colors.text }]}>
          {title}
        </Title>
      ) : null}
      <LiveText style={[styles.meta, { color: colors.muted }]}>
        Can&apos;t reach {sourceName ?? "the source"}, and this isn&apos;t saved on this phone. It opens here once the source is back.
      </LiveText>
    </View>
  );
}

const styles = StyleSheet.create({
  head: { paddingHorizontal: 16, paddingTop: 6 },
  title: { fontFamily: MONO, fontSize: 24, lineHeight: 30, fontWeight: "700", letterSpacing: -0.5, marginTop: 8 },
  meta: { fontFamily: MONO, fontSize: 13, lineHeight: 23, marginTop: 4 },
});
