/** The sentences of a card and a receipt, each in one look. */
import type { ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import type { KeyTitle } from "@cadenza/app-state/keys/plan";
import type { KeyLine } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { Text } from "../../ui/Text";

/** What to look at in an address, each on a line of its own. */
export const oddOf = ({ unusual, long }: KeyTitle): string[] => [
  ...(unusual ? [agentKeys.card.unusual] : []),
  ...(long ? [agentKeys.card.long] : []),
];

/** A sentence with the name of a computer in it, which opens that computer. */
export function ByLine({ line, onComputer }: { line: KeyLine; onComputer?: () => void }) {
  return (
    <>
      {line.before}
      {line.computer ? (
        <Text style={[styles.name, onComputer && styles.link]} accessibilityRole={onComputer && "link"} onPress={onComputer}>
          {line.computer}
        </Text>
      ) : null}
      {line.after}
    </>
  );
}

/** What the agent says it is for: its own words, so they stand in quotes and never as Cadenza's. */
export function AgentSays({ why }: { why: string }) {
  const { colors } = useTheme();
  return (
    <View style={[styles.says, { borderColor: colors.lineStrong }]}>
      <Text style={[styles.small, { color: colors.muted }]}>{agentKeys.card.says}</Text>
      <Text style={[styles.text, { color: colors.text2 }]}>{`“${why}”`}</Text>
    </View>
  );
}

export function IconLine({ icon, children }: { icon: IconName; children: ReactNode }) {
  const { colors } = useTheme();
  return (
    <View style={styles.line}>
      <Icon name={icon} size={18} color={colors.text2} />
      <Text style={[styles.text, styles.fill, { color: colors.text }]}>{children}</Text>
    </View>
  );
}

/** strong: to be read before a button is pressed. */
export function Plain({ children, strong }: { children: ReactNode; strong?: boolean }) {
  const { colors } = useTheme();
  return <Text style={[styles.text, { color: strong ? colors.text : colors.text2 }]}>{children}</Text>;
}

const styles = StyleSheet.create({
  name: { fontFamily: MONO },
  link: { textDecorationLine: "underline" },
  says: { borderLeftWidth: 2, paddingLeft: 12, gap: 2 },
  small: { fontFamily: MONO, fontSize: 13, lineHeight: 18 },
  text: { fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  line: { flexDirection: "row", gap: 8 },
  fill: { flex: 1 },
});
