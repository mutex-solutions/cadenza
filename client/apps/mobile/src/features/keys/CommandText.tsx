import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

/** From here on a command is a script: it is drawn at the size of the text. */
const LONG_LINES = 4;

/** A command as it will run, whole: its own lines, and a mark where a line only goes on below because the phone is narrow. */
export function CommandText({ command, small, testID }: { command: string; small?: boolean; testID?: string }) {
  const lines = command.split("\n");
  return (
    <View testID={testID} accessible accessibilityLabel={command}>
      {lines.map((line, i) => (
        <CommandLine key={i} line={line} small={small || lines.length > LONG_LINES} />
      ))}
    </View>
  );
}

function CommandLine({ line, small }: { line: string; small: boolean }) {
  const { colors } = useTheme();
  const [rows, setRows] = useState(1);
  const size = small ? styles.small : styles.line;
  return (
    <View style={styles.row}>
      <Text style={[size, { color: colors.muted }]} accessibilityElementsHidden importantForAccessibility="no-hide-descendants">
        {` ${"\n↳".repeat(rows - 1)}`}
      </Text>
      <Text style={[size, styles.fill, { color: colors.text }]} onTextLayout={(e) => setRows(Math.max(1, e.nativeEvent.lines.length))}>
        {line || " "}
      </Text>
    </View>
  );
}

const styles = StyleSheet.create({
  row: { flexDirection: "row", gap: 6 },
  fill: { flex: 1 },
  line: { fontFamily: MONO, fontSize: 16, lineHeight: 23, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 20, fontWeight: "500" },
});
