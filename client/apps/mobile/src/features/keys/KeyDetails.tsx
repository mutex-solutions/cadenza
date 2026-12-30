import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Text } from "../../ui/Text";

/** Where a command runs, or where on a page the values go. Shut until asked for; open: something in it should be seen. */
export function KeyDetails({ items, note, open }: { items: readonly (readonly [string, string])[]; note?: string; open?: boolean }) {
  const { colors } = useTheme();
  const [shown, setShown] = useState(!!open);
  return (
    <View>
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ expanded: shown }}
        onPress={() => setShown(!shown)}
        style={({ pressed }) => [styles.head, { opacity: pressed ? 0.6 : 1 }]}
      >
        <Icon name={shown ? "down" : "chev"} size={14} color={colors.text2} />
        <Text style={[styles.link, { color: colors.text2 }]}>{agentKeys.card.details}</Text>
      </Pressable>
      {shown ? (
        <View style={styles.items}>
          {items.map(([name, value], i) => (
            <View key={i} accessible>
              <Text style={[styles.text, { color: colors.text2 }]}>{name}</Text>
              <Text style={[styles.text, styles.value, { color: colors.text }]}>{value}</Text>
            </View>
          ))}
          {note ? <Text style={[styles.text, { color: colors.warn }]}>{note}</Text> : null}
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  head: { flexDirection: "row", alignItems: "center", gap: 4, minHeight: 44, alignSelf: "flex-start", paddingRight: 12 },
  link: { fontFamily: MONO, fontSize: 13, textDecorationLine: "underline" },
  items: { gap: 8 },
  text: { fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  value: { fontWeight: "500" },
});
