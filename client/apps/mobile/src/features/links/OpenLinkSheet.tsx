import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { MONO, useTheme } from "../../theme";
import { Sheet } from "../../ui/Sheet";
import { CardButton } from "../artifact/CardButton";

/** + → Open a link (R46): paste a Cadenza link someone sent you. */
export function OpenLinkSheet(props: { visible: boolean; message: string; onOpen: (text: string) => void; onClose: () => void }) {
  const { colors } = useTheme();
  const [text, setText] = useState("");
  return (
    <Sheet visible={props.visible} title="Open a link" onClose={props.onClose}>
      <TextInput
        testID="link-input"
        value={text}
        onChangeText={setText}
        placeholder="https://…"
        placeholderTextColor={colors.muted}
        accessibilityLabel="Link"
        autoCapitalize="none"
        autoCorrect={false}
        keyboardType="url"
        onSubmitEditing={() => props.onOpen(text)}
        style={[styles.input, { color: colors.text, borderColor: colors.line, backgroundColor: colors.bg }]}
      />
      {props.message ? (
        <Text accessibilityLiveRegion="polite" style={[styles.msg, { color: colors.text2 }]}>
          {props.message}
        </Text>
      ) : null}
      <View style={styles.actions}>
        <CardButton label="Open" primary disabled={!text.trim()} onPress={() => props.onOpen(text)} />
      </View>
    </Sheet>
  );
}

const styles = StyleSheet.create({
  input: { minHeight: 48, borderWidth: 1, borderRadius: 4, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15, marginHorizontal: 8 },
  msg: { fontFamily: MONO, fontSize: 13, padding: 8 },
  actions: { flexDirection: "row", justifyContent: "flex-end", padding: 8 },
});
