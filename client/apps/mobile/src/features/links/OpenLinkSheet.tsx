import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Field } from "../../ui/Field";
import { Sheet } from "../../ui/Sheet";
import { CardButton } from "../artifact/CardButton";
import { LiveText } from "../../ui/spoken";

/** + → Open a link: paste a Cadenza link someone sent you. */
export function OpenLinkSheet(props: { visible: boolean; message: string; onOpen: (text: string) => void; onClose: () => void }) {
  const { colors } = useTheme();
  const [text, setText] = useState("");
  return (
    <Sheet visible={props.visible} title="Open a link" onClose={props.onClose}>
      <Field
        label="Link"
        testID="link-input"
        value={text}
        onChangeText={setText}
        placeholder="https://…"
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        onSubmitEditing={() => props.onOpen(text)}
      />
      {props.message ? <LiveText style={[styles.msg, { color: colors.text2 }]}>{props.message}</LiveText> : null}
      <View style={styles.actions}>
        <CardButton label="Open" primary disabled={!text.trim()} onPress={() => props.onOpen(text)} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  msg: { fontFamily: MONO, fontSize: 13, padding: 8 },
  actions: { flexDirection: "row", justifyContent: "flex-end", padding: 8 },
});
