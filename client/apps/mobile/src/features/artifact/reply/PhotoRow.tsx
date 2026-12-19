/** Add photo / Take photo, and how many are attached. */
import { View } from "react-native";
import { Text } from "../../../ui/Text";
import type { Colors } from "../../../theme";
import { Button } from "../../../ui/Button";
import { replyStyles as styles } from "./replyStyles";

export function PhotoRow(props: { count: number; onAdd: (s: "library" | "camera") => void; colors: Colors }) {
  return (
    <View style={styles.row}>
      <Button title="Add photo" onPress={() => props.onAdd("library")} />
      <Button title="Take photo" onPress={() => props.onAdd("camera")} />
      {props.count ? <Text style={{ color: props.colors.muted, alignSelf: "center" }}>{props.count} attached</Text> : null}
    </View>
  );
}
