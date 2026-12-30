import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { agentMark, type LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { FermataIcon, Icon } from "../../ui/Icon";
import { useLargeText } from "../../ui/useLargeText";
import { FoldHeading } from "./FoldHeading";
import { Mark } from "./RowFactLines";
import { WaitsText, waitsLabel } from "./WaitsText";

type Heading = Extract<LibraryRow, { kind: "starred" | "day" | "band" | "group" | "session" }>;

/**
 * The headings between groups (★ Starred, sources, clients, sessions); the dots are hidden from screen readers.
 * With onFold a tap folds or opens a group, or an old session.
 */
export function RowHeading(props: { row: Heading; onSignIn: (sourceId: string) => void; onFold?: () => void }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const r = props.row;
  if (r.kind === "starred") {
    return (
      <View testID="day-starred" style={styles.mach} accessible accessibilityRole="header" accessibilityLabel="Starred">
        <Icon name="star" size={17} color={colors.warn} fill={colors.warn} />
        <Text style={[styles.h2, { color: colors.text }]}>Starred</Text>
      </View>
    );
  }
  if (r.kind === "day") {
    return (
      <View testID={`day-${r.key}`} style={styles.mach} accessible accessibilityRole="header" accessibilityLabel={r.title}>
        {r.need ? <FermataIcon size={17} color={colors.accentInk} /> : null}
        <Text style={[styles.h2, styles.yours, { color: r.need ? colors.accentInk : colors.text }]}>{r.title}</Text>
      </View>
    );
  }
  if (r.kind === "band") {
    return (
      <View
        style={[styles.mach, styles.band]}
        accessibilityRole="header"
        accessible
        accessibilityLabel={[r.name, r.detail].filter(Boolean).join(", ")}
      >
        <Title words={r.name} style={[styles.h2, styles.name, { color: colors.text }]}>
          {r.name} <Text style={[styles.detail, { color: colors.muted }]}>{r.detail}</Text>
        </Title>
        {r.signedOut ? (
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={[`${S.account.signIn} to ${r.name}`, r.hint].filter(Boolean).join(", ")}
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
    // A computer says how many sessions it has; other groups how many artifacts.
    const waits = r.waits && { ...r.waits, total: r.online === undefined ? r.waits.total : 0 };
    const words = waits ? waitsLabel(waits) : "";
    return (
      <FoldHeading
        testID={`group-${r.key}`}
        style={styles.mach}
        label={[r.title, r.detail, words].filter(Boolean).join(", ")}
        open={!r.folded}
        onPress={props.onFold}
      >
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
        <View style={styles.words}>
          {/* No line limit: the number of sessions at its end is never cut off. */}
          <Title words={r.title} style={[styles.h2, { color: colors.text }]}>
            <Text style={r.online === undefined ? styles.yours : null}>{r.title}</Text>
            {r.detail ? (
              <Text style={[styles.detail, { color: colors.muted }]}>
                {"  "}
                {r.online ? <Text style={{ color: colors.good, fontWeight: "600" }}>{state}</Text> : state}
                {rest.length ? ` · ${rest.join(" · ")}` : ""}
              </Text>
            ) : null}
          </Title>
          {waits ? <WaitsText waits={waits} /> : null}
        </View>
      </FoldHeading>
    );
  }
  const old = r.open !== undefined;
  // Large text goes on in the next line instead of being cut.
  const lines = large ? undefined : 1;
  return (
    <FoldHeading
      testID={`session-${r.key}`}
      style={[styles.sess, old && styles.old]}
      label={[r.agent, r.repo, r.when, r.waits ? waitsLabel(r.waits) : ""].filter(Boolean).join(", ")}
      open={r.open}
      onPress={old ? props.onFold : undefined}
    >
      <Mark of={agentMark(r.agentId)} />
      <View style={styles.words}>
        <View style={[styles.who, large && styles.wrap]}>
          <Text style={[styles.agent, large && styles.shrink, { color: colors.text }]} numberOfLines={lines}>
            {r.agent}
          </Text>
          <Text style={[styles.repo, { color: colors.text2 }]} numberOfLines={lines}>
            {r.repo}
          </Text>
          <Text style={[styles.when, large && styles.shrink, { color: colors.muted }]} numberOfLines={lines}>
            {[r.short, r.when].filter(Boolean).join(" · ")}
          </Text>
        </View>
        {r.waits ? <WaitsText waits={r.waits} /> : null}
      </View>
    </FoldHeading>
  );
}

const styles = StyleSheet.create({
  mach: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 22, paddingBottom: 10, paddingHorizontal: 16 },
  band: { paddingTop: 26 },
  shrink: { flexShrink: 1 },
  name: { flex: 1 },
  h2: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500" },
  yours: { fontWeight: "700" },
  detail: { fontFamily: MONO, fontSize: 13, fontWeight: "400" },
  dot: { width: 13, height: 13, borderRadius: 6.5, borderWidth: 3 },
  signInHit: { minHeight: 44, justifyContent: "center", marginLeft: "auto" },
  signIn: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
  sess: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 6, paddingBottom: 8, paddingHorizontal: 18 },
  old: { paddingVertical: 6 },
  words: { flex: 1, minWidth: 0 },
  who: { flexDirection: "row", alignItems: "center", gap: 8 },
  wrap: { flexWrap: "wrap" },
  agent: { fontFamily: MONO, fontSize: 15, fontWeight: "600", flexShrink: 0 },
  repo: { fontFamily: MONO, fontSize: 15, flexShrink: 1 },
  when: { fontFamily: MONO, fontSize: 12, marginLeft: "auto", flexShrink: 0 },
});
