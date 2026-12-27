/** "They will see you as @mai.tran Change": above the button that makes the name live. Nothing once it is, or without names. */
import { StyleSheet, View } from "react-native";
import type { NameLine } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { useLargeText } from "../../ui/useLargeText";
import { NameField } from "./NameField";
import { useNameLineState } from "./useNameLine";

export function SeenAs({ line, where, busy }: { line: NameLine | undefined; where: keyof typeof S.names.seen; busy?: boolean }) {
  const { colors } = useTheme();
  const state = useNameLineState(line);
  const large = useLargeText();
  if (!line || !state || (!state.name && !state.look)) return null;
  const words = S.names.seen[where];
  return (
    <View testID="seen-as">
      {!state.name ? null : state.open ? (
        <NameField
          inCard
          label={words}
          typed={state.typed}
          refusal={state}
          hint={state.asks && !state.typed && !state.look ? S.names.choose : undefined}
          disabled={busy}
          onType={(t) => line.type(t)}
          onPick={(n) => line.pick(n)}
        />
      ) : (
        <View style={large ? styles.under : styles.row}>
          <Text style={[styles.text, large && styles.whole, { color: colors.text }]}>
            {words} <Text style={styles.name}>@{state.name}</Text>
            {state.server ? ` on ${state.server}` : ""}
          </Text>
          <LinkButton
            label={S.names.change}
            accessibilityLabel={`${S.names.change} @${state.name}`}
            disabled={busy}
            onPress={() => line.change()}
            testID="seen-as-change"
          />
        </View>
      )}
      {state.look ? <LiveText style={[styles.text, { color: colors.danger }]}>{state.look}</LiveText> : null}
    </View>
  );
}

const styles = StyleSheet.create({
  // Change stays at the right however long the name is; with large text under the words, as in the cells around it.
  row: { flexDirection: "row", alignItems: "center", gap: 12 },
  under: { alignItems: "flex-end" },
  whole: { alignSelf: "stretch" },
  text: { flexGrow: 1, flexShrink: 1, fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  name: { fontWeight: "700" },
});
