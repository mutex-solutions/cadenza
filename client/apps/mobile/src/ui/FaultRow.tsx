import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { Icon } from "./Icon";
import { useSpokenOnIOS } from "./spoken";
import { Text } from "./Text";
import { Title } from "./Title";
import { useLargeText, useTextScale } from "./useLargeText";

/**
 * A failure, the same row everywhere: a sign, the words and the one thing that mends it. Mended, it keeps its place and
 * says so (`done`).
 */
export function FaultRow(props: {
  words: string;
  /** What it is about, above the words. */
  head?: string;
  /** What it is about when the row above says it already: only a screen reader hears it. */
  who?: string;
  done?: boolean;
  fix?: { label: string; onPress: () => void; disabled?: boolean };
  testID?: string;
}) {
  const { colors } = useTheme();
  const large = useLargeText();
  const scale = useTextScale();
  const about = props.head ?? props.who;
  const said = [about, props.words].filter(Boolean).join(", ");
  useSpokenOnIOS(said);
  const { fix } = props;
  return (
    <View testID={props.testID} style={[styles.row, large && styles.wrap]}>
      <Icon name={props.done ? "check" : "alert"} size={22 * scale} color={props.done ? colors.good : colors.danger} />
      <View style={[styles.words, large && styles.wide]} accessible accessibilityLiveRegion="polite" accessibilityLabel={said}>
        {props.head ? <Title style={[styles.title, { color: colors.text }]}>{props.head}</Title> : null}
        <Text style={[props.head ? styles.under : styles.title, { color: colors.text }]}>{props.words}</Text>
      </View>
      {fix ? (
        <Pressable
          testID={props.testID ? `${props.testID}-fix` : undefined}
          accessibilityRole="button"
          accessibilityLabel={`${fix.label}, ${said}`}
          accessibilityState={{ disabled: !!fix.disabled }}
          disabled={fix.disabled}
          onPress={fix.onPress}
          style={({ pressed }) => [
            styles.fix,
            { borderColor: colors.edge, backgroundColor: pressed ? colors.sheet2 : colors.sheet, opacity: fix.disabled ? 0.5 : 1 },
          ]}
        >
          <Text style={[styles.fixText, { color: colors.text }]}>{fix.label}</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", alignItems: "center", gap: 10, minHeight: 50, paddingTop: 3, paddingBottom: 2, paddingHorizontal: 16 },
  wrap: { flexWrap: "wrap", alignContent: "center" },
  words: { flex: 1, minWidth: 0 },
  wide: { flexBasis: "60%" },
  title: { fontFamily: MONO, fontSize: 16, lineHeight: 22 },
  under: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
  fix: { minHeight: 44, borderWidth: 1, borderRadius: 12, paddingHorizontal: 12, justifyContent: "center", marginLeft: "auto" },
  fixText: { fontFamily: MONO, fontSize: 15, fontWeight: "600" },
});
