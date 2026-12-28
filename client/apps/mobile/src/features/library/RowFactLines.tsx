import { StyleSheet, View } from "react-native";
import type { RowFacts } from "@cadenza/app-state";
import { agentColor, MONO, useTheme } from "../../theme";
import { FermataIcon, Icon } from "../../ui/Icon";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";

/** The names of the agents take the same room, so the type starts at one place. */
const NAME_LETTERS = 11;
/** The width of one letter of a fact. */
const LETTER = 7.5;
/** Gives way before the rest of its line. A larger number than this is more than the layout can add up. */
const FIRST = 1000;

/**
 * Under a row's title: from whom, what it is and who can see it, at the same places on every row, and what waits. In a
 * line that is full the details leave first, then the empty room after a short name, then the words beside the sign, the
 * last of them first, then the type is shortened. Words leave whole: what doesn't fit drops to a second line nobody sees.
 */
export function RowFactLines({ facts }: { facts: RowFacts }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const { from, see, wait } = facts;
  const muted = [styles.fact, { color: colors.muted }];
  const name = (
    <View style={[styles.from, large && styles.shrink]}>
      <Mark of={from} />
      <Text testID="row-from" style={[styles.fact, styles.shrink, { color: colors.text2 }]}>
        {from.name}
      </Text>
    </View>
  );
  const type = (
    <Text testID="row-type" numberOfLines={1} style={[muted, styles.type]}>
      {facts.type}
    </Text>
  );
  const sign = see ? <Icon name={see.icon === "people" ? "users" : see.icon} size={16} color={colors.muted} /> : null;
  return (
    <>
      {large ? (
        <>
          <View style={[styles.line, styles.apart]}>
            {name}
            {sign}
          </View>
          <View style={styles.line}>{type}</View>
        </>
      ) : (
        <View style={[styles.line, styles.one]}>
          {name}
          <View testID="row-room" style={[styles.room, { width: 10 + Math.max(0, NAME_LETTERS - from.name.length) * LETTER }]} />
          {/* Apart, because one line gives way in two steps only. */}
          <View style={[styles.line, styles.rest]}>
            {type}
            <View style={styles.details}>
              <View style={styles.none} />
              {facts.details.toReversed().map((d) => (
                <Text key={d} style={muted}>{`· ${d}`}</Text>
              ))}
            </View>
            {see ? (
              <View testID="row-see" style={[styles.line, styles.see]}>
                <View style={styles.words}>
                  <View style={styles.none} />
                  {see.words.map((w, i) => (
                    <Text key={w} style={muted}>
                      {i ? `· ${w}` : w}
                    </Text>
                  ))}
                  <View style={styles.spare} />
                </View>
                {sign}
              </View>
            ) : null}
          </View>
        </View>
      )}
      {wait || facts.also ? (
        <View style={styles.waits}>
          {wait ? <Wait wait={wait} /> : null}
          {facts.also ? <Text style={[muted, styles.shrink]}>{facts.also}</Text> : null}
        </View>
      ) : null}
    </>
  );
}

/** A small tint beside a name, the same in headings and rows: filled for an agent, an outline for a person. */
export function Mark({ of: from }: { of: Pick<RowFacts["from"], "mark" | "agent"> }) {
  const { colors } = useTheme();
  const agent = from.mark === "agent";
  return (
    <View
      testID="row-mark"
      style={[
        styles.mark,
        agent ? { backgroundColor: `${agentColor(colors, from.agent ?? "")}99` } : { borderWidth: 1, borderColor: colors.muted },
        from.mark === "person" && styles.round,
        from.mark === "unknown" && styles.dashed,
      ]}
    />
  );
}

function Wait({ wait }: { wait: NonNullable<RowFacts["wait"]> }) {
  const { colors } = useTheme();
  const { icon, tone } = wait;
  const strong = tone === "need" || tone === "new";
  const color = strong ? colors.accentInk : tone === "good" ? colors.good : colors.text2;
  return (
    <View style={styles.wait}>
      {icon === "dot" ? <NewDot /> : null}
      {icon === "needs" ? <FermataIcon size={15} color={color} /> : null}
      {icon && icon !== "dot" && icon !== "needs" ? <Icon name={icon} size={15} color={color} /> : null}
      <Text testID="row-wait" style={[styles.fact, styles.shrink, strong && styles.strong, { color }]}>
        {tone === "need" ? wait.short : wait.text}
      </Text>
    </View>
  );
}

/** The dot of what is new or updated. */
export function NewDot() {
  const { colors } = useTheme();
  return <View testID="new-dot" style={[styles.dot, { backgroundColor: colors.accent }]} />;
}

const LINE = 20;
const styles = StyleSheet.create({
  line: { flexDirection: "row", alignItems: "center", gap: 5 },
  one: { minHeight: LINE },
  apart: { justifyContent: "space-between" },
  fact: { fontFamily: MONO, fontSize: 12.5, lineHeight: LINE },
  from: { flexDirection: "row", alignItems: "center", gap: 5, flexShrink: 0, maxWidth: "85%" },
  room: { flexShrink: FIRST, minWidth: 10 },
  // Not `flex: 1`: its width then counts as none, and nothing gives way.
  rest: { flexGrow: 1, flexShrink: 1 },
  mark: { width: 8, height: 8, borderRadius: 2 },
  round: { borderRadius: 4 },
  dashed: { borderStyle: "dashed" },
  type: { flexShrink: 1, minWidth: 16, maxWidth: 190 }, // a template's title may be long
  details: {
    flex: 1,
    height: LINE,
    flexDirection: "row-reverse",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    columnGap: 5,
    overflow: "hidden",
  },
  none: { width: 0, height: LINE },
  // The sign and the gap before it.
  see: { flexShrink: FIRST, minWidth: 21, justifyContent: "flex-end" },
  words: {
    height: LINE,
    flexShrink: 1,
    flexDirection: "row",
    flexWrap: "wrap",
    justifyContent: "flex-end",
    // Also before the first word: without it a word is squeezed into the line and cut, and does not leave.
    columnGap: 5,
    overflow: "hidden",
  },
  // Leaves before a word does, when the line lacks a hair.
  spare: { width: 1, height: LINE, marginLeft: -5 },
  waits: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 10 },
  wait: { flexDirection: "row", alignItems: "center", gap: 5, flexShrink: 1 },
  strong: { fontWeight: "600" },
  dot: { width: 8, height: 8, borderRadius: 4 },
  shrink: { flexShrink: 1 },
});
