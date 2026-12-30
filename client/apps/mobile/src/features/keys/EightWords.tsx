import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** The words to compare, numbered as the computer's own terminal shows them. */
export function EightWords({ words }: { words: readonly string[] }) {
  const { colors } = useTheme();
  return (
    <View testID="eight-words" style={styles.words}>
      {words.map((word, i) => (
        <View
          key={i}
          accessible
          accessibilityLabel={`${i + 1}, ${word}`}
          style={[styles.word, { backgroundColor: colors.sheet2, borderColor: colors.line }]}
        >
          <Text style={[styles.number, { color: colors.muted }]}>{i + 1}</Text>
          <Text style={[styles.text, { color: colors.text }]}>{word}</Text>
        </View>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  words: { flexDirection: "row", flexWrap: "wrap", gap: 6 },
  word: {
    flexDirection: "row",
    alignItems: "baseline",
    gap: 10,
    flexGrow: 1,
    flexBasis: 140,
    paddingVertical: 6,
    paddingHorizontal: 12,
    borderRadius: 8,
    borderWidth: 1,
  },
  number: { fontFamily: MONO, fontSize: 12 },
  text: { fontFamily: MONO, fontSize: 16, lineHeight: 24, fontWeight: "600", flexShrink: 1 },
});
