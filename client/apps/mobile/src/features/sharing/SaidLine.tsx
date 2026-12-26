/**
 * What Share says after a press, under what scrolls. Its room is always there: a line that pushed the buttons up would
 * put another one under a second tap.
 */
import { StyleSheet, View } from "react-native";
import { Note } from "../../ui/Note";

export function SaidLine({ said }: { said: string }) {
  return (
    <View
      testID="share-said-room"
      style={said ? null : styles.empty}
      accessibilityElementsHidden={!said}
      importantForAccessibility={said ? "auto" : "no-hide-descendants"}
    >
      <Note tone="strong" testID={said ? "share-said" : undefined}>
        {said || "\u00a0"}
      </Note>
    </View>
  );
}

const styles = StyleSheet.create({
  empty: { opacity: 0 },
});
