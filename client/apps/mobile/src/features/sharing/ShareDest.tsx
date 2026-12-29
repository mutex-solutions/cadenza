/** A card in Share: an icon, the place's name with its address under it, one line, then what the card holds. The place used last says so. */
import type { ReactNode } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";

export function ShareDest(props: {
  icon: IconName;
  /** A few words over the name saying what the card is for. */
  lead?: string;
  title: string;
  address?: string;
  line?: string;
  /** The place used last on this phone. */
  last?: boolean;
  /** Makes the top of the card a button, for a source to connect. */
  onPress?: () => void;
  disabled?: boolean;
  testID?: string;
  children?: ReactNode;
}) {
  const { colors } = useTheme();
  const head = (
    <>
      <View style={[styles.ico, { backgroundColor: colors.surface }]}>
        <Icon name={props.icon} size={18} color={props.onPress ? colors.accentInk : colors.text2} />
      </View>
      <View style={styles.tx}>
        {props.lead ? <Text style={[styles.lead, { color: colors.text2 }]}>{props.lead}</Text> : null}
        <Title style={[styles.title, { color: props.onPress ? colors.accentInk : colors.text }]}>{props.title}</Title>
        {props.address ? <Text style={[styles.address, { color: colors.text2 }]}>{props.address}</Text> : null}
        {props.last ? <Text style={[styles.last, { color: colors.accentInk }]}>Last used</Text> : null}
        {props.line ? <Text style={[styles.line, { color: colors.muted }]}>{props.line}</Text> : null}
      </View>
    </>
  );
  return (
    <View
      testID={props.testID}
      style={[styles.dest, { backgroundColor: colors.sheet, borderColor: props.last ? colors.accent : colors.line }]}
    >
      {props.onPress ? (
        <Pressable
          testID={props.testID ? `${props.testID}-open` : undefined}
          accessibilityRole="button"
          accessibilityLabel={props.lead ? `${props.lead}: ${props.title}` : props.title}
          accessibilityHint={[props.address, props.last && "Last used", props.line].filter(Boolean).join(", ") || undefined}
          accessibilityState={{ disabled: !!props.disabled }}
          disabled={props.disabled}
          onPress={props.onPress}
          style={({ pressed }) => [styles.head, { opacity: pressed || props.disabled ? 0.6 : 1 }]}
        >
          {head}
        </Pressable>
      ) : (
        <View style={styles.head}>{head}</View>
      )}
      {props.children}
    </View>
  );
}

const styles = StyleSheet.create({
  dest: { borderWidth: 1, borderRadius: 16, padding: 12, gap: 10 },
  head: { flexDirection: "row", alignItems: "flex-start", gap: 12 },
  ico: { width: 36, height: 36, borderRadius: 10, alignItems: "center", justifyContent: "center" },
  tx: { flex: 1, minWidth: 0, gap: 2 },
  lead: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18, fontWeight: "600" },
  title: { fontFamily: MONO, fontSize: 15, lineHeight: 20, fontWeight: "600" },
  address: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  line: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  last: { fontFamily: MONO, fontSize: 11.5, lineHeight: 16, fontWeight: "600" },
});
