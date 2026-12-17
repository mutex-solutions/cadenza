import { Pressable, StyleSheet, Text, View } from "react-native";
import type { LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";

type Heading = Exclude<LibraryRow, { kind: "item" }>;

/**
 * The headings between rows (plan §5.1, R90): Starred, a `# Source` band per
 * source, `## Yours`, a machine with its state, a session (agent and repo).
 * Decoration (#, dots) is hidden from screen readers.
 */
export function RowHeading(props: { row: Heading; onSignIn: (sourceId: string) => void }) {
  const { colors } = useTheme();
  const r = props.row;
  if (r.kind === "starred") {
    return (
      <Text accessibilityRole="header" style={[styles.group, { color: colors.text }]}>
        <Text style={{ color: colors.accentInk }} importantForAccessibility="no">
          ★{" "}
        </Text>
        Starred
      </Text>
    );
  }
  if (r.kind === "band") {
    return (
      <View style={styles.band} accessibilityRole="header" accessible accessibilityLabel={`${r.name}, ${r.detail}`}>
        <Text style={[styles.bandName, { color: colors.text }]}>
          <Text style={{ color: colors.accentInk }}># </Text>
          {r.name} <Text style={[styles.detail, { color: colors.muted }]}>{r.detail}</Text>
        </Text>
        {r.signedOut ? (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`${S.account.signIn} to ${r.name}`}
            onPress={() => props.onSignIn(r.sourceId)}
            style={styles.signInHit}
          >
            <Text style={[styles.signIn, { color: colors.accentInk }]}>{S.account.signIn}</Text>
          </Pressable>
        ) : null}
      </View>
    );
  }
  if (r.kind === "group") {
    const dot = r.online === undefined ? "" : r.online ? "● " : "○ ";
    return (
      <Text accessibilityRole="header" accessibilityLabel={`${r.title}, ${r.detail}`} style={[styles.group, { color: colors.text }]}>
        <Text style={{ color: r.online ? colors.good : colors.accentInk }}>{dot || "## "}</Text>
        {r.title} <Text style={[styles.detail, { color: colors.muted }]}>{r.detail}</Text>
      </Text>
    );
  }
  return (
    <Text
      accessibilityRole="header"
      accessibilityLabel={`${r.agent}, ${r.repo}, ${r.when}`}
      style={[styles.session, { color: colors.text2 }]}
    >
      <Text style={{ fontWeight: "700", color: colors.text }}>{r.agent}</Text> {r.repo}{" "}
      <Text style={{ color: colors.muted }}>· {r.when}</Text>
    </Text>
  );
}

const styles = StyleSheet.create({
  band: { flexDirection: "row", alignItems: "center", gap: 12, paddingHorizontal: 14, paddingTop: 22, paddingBottom: 6 },
  bandName: { flex: 1, fontFamily: MONO, fontSize: 16, fontWeight: "700" },
  detail: { fontFamily: MONO, fontSize: 12, fontWeight: "400" },
  signInHit: { minHeight: 44, justifyContent: "center" },
  signIn: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  group: { fontFamily: MONO, fontSize: 15, fontWeight: "700", paddingHorizontal: 14, paddingTop: 18, paddingBottom: 6 },
  session: { fontFamily: MONO, fontSize: 13, paddingHorizontal: 14, paddingTop: 10, paddingBottom: 4 },
});
