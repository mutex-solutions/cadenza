/** A bottom-sheet confirmation for an action you should think about first. */
import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { Text } from "./Text";
import { MONO, useTheme } from "../theme";
import { Button } from "./Button";
import { Message } from "./Message";
import { Sheet } from "./Sheet";

export function ConfirmSheet(props: {
  visible: boolean;
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel: string;
  /** Shown inside the sheet when the action failed, so it isn't hidden by the modal. */
  error?: string;
  danger?: boolean;
  busy?: boolean;
  onConfirm: () => void;
  onCancel: () => void;
  /** A choice that goes with the action, between the message and the buttons. */
  children?: ReactNode;
}) {
  const { colors } = useTheme();
  return (
    <Sheet visible={props.visible} title={props.title} onClose={props.onCancel} testID="confirm-sheet">
      <Text style={[styles.message, { color: colors.text2 }]}>{props.message}</Text>
      {props.children}
      {props.error ? <Message kind="error">{props.error}</Message> : null}
      <View testID="confirm-buttons" style={styles.actions}>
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
  actions: { flexDirection: "row", flexWrap: "wrap", justifyContent: "flex-end", gap: 8, paddingHorizontal: 8, paddingBottom: 8 },
});
