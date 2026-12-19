import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { agentInitials, type LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { agentColor, MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { useShape } from "../../ui/shape";

type Heading = Exclude<LibraryRow, { kind: "item" }>;

/**
 * The headings between groups (the mock's `.mach` and `.sess-h`): ★ Starred,
 * a `# Source` band per source, `## Yours`, `## vm0 online · 3 sessions`,
 * and a session (agent badge, agent, repo, short id and time). Decoration
 * (#, dots) is hidden from screen readers.
 */
export function RowHeading(props: { row: Heading; onSignIn: (sourceId: string) => void }) {
  const { colors } = useTheme();
  const shape = useShape();
  const r = props.row;
  if (r.kind === "starred") {
    return (
      <View style={styles.mach} accessible accessibilityRole="header" accessibilityLabel="Starred">
        <Icon name="star" size={17} color={colors.warn} fill={colors.warn} />
        <Text style={[styles.h2, { color: colors.text }]}>Starred</Text>
      </View>
    );
  }
  if (r.kind === "band") {
    return (
      <View style={[styles.mach, styles.band]} accessibilityRole="header" accessible accessibilityLabel={`${r.name}, ${r.detail}`}>
        <Text style={[styles.h2, styles.shrink, { color: colors.text }]} numberOfLines={2}>
          {shape.hashes ? <Text style={{ color: colors.accent }}># </Text> : null}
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
    const [state, ...rest] = r.detail.split(" · ");
    return (
      <View style={styles.mach} accessible accessibilityRole="header" accessibilityLabel={r.detail ? `${r.title}, ${r.detail}` : r.title}>
        {r.online === undefined ? null : (
          <View
            style={[
              styles.dot,
              r.online
                ? { backgroundColor: colors.good, borderColor: colors.goodSoft }
                : { backgroundColor: colors.lineStrong, borderColor: colors.surface },
            ]}
          />
        )}
        <Text style={[styles.h2, styles.shrink, { color: colors.text }]} numberOfLines={2}>
          {shape.hashes ? <Text style={{ color: colors.accent }}>## </Text> : null}
          <Text style={r.online === undefined ? styles.yours : null}>{r.title}</Text>
          {r.detail ? (
            <Text style={[styles.detail, { color: colors.muted }]}>
              {"  "}
              {r.online ? <Text style={{ color: colors.good, fontWeight: "600" }}>{state}</Text> : state}
              {rest.length ? ` · ${rest.join(" · ")}` : ""}
            </Text>
          ) : null}
        </Text>
      </View>
    );
  }
  const tint = agentColor(colors, r.agentId);
  return (
    <View
      style={styles.sess}
      accessible
      accessibilityRole="header"
      accessibilityLabel={[r.agent, r.repo, r.when].filter(Boolean).join(", ")}
    >
      <View style={[styles.badge, { backgroundColor: `${tint}24` }]}>
        <Text style={[styles.badgeText, { color: tint }]}>{agentInitials(r.agentId)}</Text>
      </View>
      <Text style={[styles.agent, { color: colors.text }]} numberOfLines={1}>
        {r.agent}
      </Text>
      <Text style={[styles.repo, { color: colors.text2 }]} numberOfLines={1}>
        {r.repo}
      </Text>
      <Text style={[styles.when, { color: colors.muted }]} numberOfLines={1}>
        {[r.short, r.when].filter(Boolean).join(" · ")}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  mach: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 22, paddingBottom: 10, paddingHorizontal: 16 },
  band: { paddingTop: 26 },
  shrink: { flexShrink: 1 },
  h2: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500" },
  yours: { fontWeight: "700" },
  detail: { fontFamily: MONO, fontSize: 13, fontWeight: "400" },
  dot: { width: 13, height: 13, borderRadius: 6.5, borderWidth: 3 },
  signInHit: { minHeight: 44, justifyContent: "center", marginLeft: "auto" },
  signIn: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  sess: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 6, paddingBottom: 8, paddingHorizontal: 18 },
  badge: { width: 30, height: 22, borderRadius: 6, alignItems: "center", justifyContent: "center" },
  badgeText: { fontFamily: MONO, fontSize: 11, fontWeight: "700" },
  agent: { fontFamily: MONO, fontSize: 15, fontWeight: "600", flexShrink: 0 },
  repo: { fontFamily: MONO, fontSize: 15, flexShrink: 1 },
  when: { fontFamily: MONO, fontSize: 12, marginLeft: "auto", flexShrink: 0 },
});
