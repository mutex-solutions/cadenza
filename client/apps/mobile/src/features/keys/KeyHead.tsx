import { useState, type ReactNode, type Ref } from "react";
import { StyleSheet, View, type HostInstance } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { useTextScale } from "../../ui/useLargeText";

/** One letter of the bold mono face, measured in its own size. */
const LETTER = 0.61;
const [LARGEST, LEAST] = [24, 14];
const ZERO = "\u200b";

/** A name breaks after its _ and an address before its dots, never inside a word; both only when nothing else helps. */
const breaks = (name: string) => name.replace(/_/g, `_${ZERO}`).replace(/\./g, `${ZERO}.`);

/**
 * What a card or a receipt is about, as the largest thing on it. It is never cut: a long one is drawn smaller, down to
 * the size of the text, and breaks after that. before: what stands in front of the name somebody registered. by: whose
 * request it was, where above doesn't say it.
 */
export function KeyHead(props: {
  above: ReactNode;
  name: string;
  before?: string;
  /** What to look at in the address, each on a line. */
  odd?: string[];
  below?: ReactNode;
  by?: ReactNode;
  headRef?: Ref<HostInstance>;
}) {
  const { colors } = useTheme();
  const scale = useTextScale();
  const [width, setWidth] = useState(0);
  const fits = width ? width / (props.name.length * LETTER * scale) : LARGEST;
  const fontSize = Math.max(LEAST, Math.min(LARGEST, Math.floor(fits * 2) / 2));
  const small = [styles.small, { color: colors.text2 }];
  return (
    <View style={styles.head} onLayout={(e) => setWidth(e.nativeEvent.layout.width)}>
      <Text style={small}>{props.above}</Text>
      {/* Read as the whole address: apart, the large part alone could be taken for it. */}
      <View ref={props.headRef} accessible accessibilityRole="header" accessibilityLabel={`${props.before ?? ""}${props.name}`}>
        {props.before ? <Text style={[styles.before, { color: colors.text2 }]}>{breaks(props.before)}</Text> : null}
        <Text style={[styles.name, { color: colors.text, fontSize, lineHeight: fontSize * 1.35 }]}>{breaks(props.name)}</Text>
      </View>
      {props.odd?.map((line) => (
        <Text key={line} style={[styles.small, { color: colors.warn }]}>
          {line}
        </Text>
      ))}
      {props.below ? <Text style={small}>{props.below}</Text> : null}
      {props.by ? <Text style={small}>{props.by}</Text> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  head: { gap: 2 },
  small: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  before: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
  name: { fontFamily: MONO, fontWeight: "700" },
});
