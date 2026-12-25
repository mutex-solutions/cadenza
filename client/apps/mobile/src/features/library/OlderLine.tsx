import { StyleSheet, View } from "react-native";
import type { LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { FoldHeading } from "./FoldHeading";
import { WaitsText, waitsLabel } from "./WaitsText";

/** One line for a computer's sessions without news for days: "Older sessions · 9"; a tap opens them in place. */
export function OlderLine(props: { row: Extract<LibraryRow, { kind: "older" }>; onToggle: () => void }) {
  const { colors } = useTheme();
  const { row } = props;
  // How many sessions is on the line; how many artifacts would be a second number for the same thing.
  const waits = { ...row.waits, total: 0 };
  const title = `${S.library.olderSessions} · ${row.count}`;
  return (
    <FoldHeading
      testID={`older-${row.key}`}
      label={[title, waitsLabel(waits)].filter(Boolean).join(" · ")}
      open={row.open}
      onPress={props.onToggle}
      style={styles.line}
    >
      <View style={styles.words}>
        <Text style={[styles.title, { color: colors.text2 }]}>{title}</Text>
        <WaitsText waits={waits} />
      </View>
    </FoldHeading>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: "row", alignItems: "center", gap: 8, paddingVertical: 8, paddingHorizontal: 16 },
  words: { flex: 1, flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 12 },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 21 },
});
