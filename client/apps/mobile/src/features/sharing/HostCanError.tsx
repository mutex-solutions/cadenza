/** Why it isn't known what a server can do, with a way to ask again. */
import { StyleSheet, View } from "react-native";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import type { HostAnswer } from "./useHostCan";

export function HostCanError({ of }: { of: HostAnswer }) {
  if (!of.error) return null;
  return (
    <View style={styles.row}>
      <Note tone="error" testID="host-can-error">
        {of.error}
      </Note>
      <LinkButton label="Try again" onPress={of.again} testID="host-can-again" />
    </View>
  );
}

const styles = StyleSheet.create({
  row: { alignItems: "flex-start" },
});
