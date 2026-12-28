import { StyleSheet, View } from "react-native";
import { Button } from "../../ui/Button";
import { Message } from "../../ui/Message";

/** Stands in the place of an artifact's page that was taken down (useFlood): without its view, what it still had to say is gone too. */
export function PageStopped(props: { onOpen: () => void }) {
  return (
    <View style={styles.box}>
      <Message kind="error">A web page in this artifact kept the app busy, so it was stopped.</Message>
      <Button title="Open again" onPress={props.onOpen} />
    </View>
  );
}

const styles = StyleSheet.create({ box: { padding: 16, gap: 12 } });
