/** A question or setting that could not be read is said in its place: an empty screen would mean nothing waits. */
import { S } from "@cadenza/strings";
import { View } from "react-native";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";

export function MentionsFailed({ onRetry, inset }: { onRetry: () => void; inset?: boolean }) {
  return (
    <View style={inset && { paddingHorizontal: 16 }}>
      <Note>{S.sharing.mentionsFailed}</Note>
      <View style={{ paddingHorizontal: 2, alignItems: "flex-start" }}>
        <LinkButton label="Try again" onPress={onRetry} />
      </View>
    </View>
  );
}
