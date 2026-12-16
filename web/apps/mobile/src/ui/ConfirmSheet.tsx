/** A bottom-sheet confirmation for an action that can't be undone. */
import { StyleSheet, Text, View } from "react-native";
import { MONO, useTheme } from "../theme";
import { Button } from "./Button";
import { Sheet } from "./Sheet";

export function ConfirmSheet(props: {
  visible: boolean;
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel: string;
  danger?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
}) {
  const { colors } = useTheme();
  return (
    <Sheet visible={props.visible} title={props.title} onClose={props.onCancel} testID="confirm-sheet">
      <Text style={[styles.message, { color: colors.text2 }]}>{props.message}</Text>
      <View style={styles.actions}>
        <Button title={props.cancelLabel} onPress={props.onCancel} disabled={props.busy} testID="confirm-cancel" />
        <Button
          title={props.confirmLabel}
          kind={props.danger ? "danger" : "primary"}
          onPress={props.onConfirm}
          busy={props.busy}
          testID="confirm-action"
        />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  message: { fontFamily: MONO, fontSize: 14, lineHeight: 20, paddingHorizontal: 8, paddingTop: 4, paddingBottom: 12 },
  actions: { flexDirection: "row", justifyContent: "flex-end", gap: 8, paddingHorizontal: 8, paddingBottom: 8 },
});
