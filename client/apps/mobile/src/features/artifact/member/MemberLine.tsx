import { Pressable, StyleSheet, View } from "react-native";
import { topLine, type Membership } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { Text } from "../../../ui/Text";

/** The owner's full name above your role, or the number of other people on your own artifact and of those invited. */
export function MemberLine({
  member,
  count,
  invited = 0,
  onPress,
}: ({ member: Membership; count?: never; invited?: never } | { member?: never; count: number; invited: number }) & {
  onPress: () => void;
}) {
  const { colors } = useTheme();
  const { whose, may } = member ? topLine(member) : { whose: S.member.others(count, invited), may: "" };
  return (
    <Pressable
      testID={member ? "member-line" : "artifact-who"}
      accessibilityRole="button"
      accessibilityLabel={may ? `${whose}, ${may}` : whose}
      onPress={onPress}
      style={({ pressed }) => [styles.line, { opacity: pressed ? 0.6 : 1 }]}
    >
      <Icon name="users" size={16} color={colors.text2} />
      <View style={styles.under}>
        <Text testID={member ? "member-name" : undefined} style={[styles.text, styles.whose, { color: colors.text }]}>
          {whose}
        </Text>
        {may ? <Text style={[styles.text, { color: colors.text2 }]}>{may}</Text> : null}
      </View>
      <Icon name="chev" size={16} color={colors.muted} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: "row", alignItems: "center", alignSelf: "flex-start", maxWidth: "100%", gap: 8, minHeight: 44 },
  under: { flexShrink: 1 },
  text: { flexShrink: 0, fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  whose: { flexShrink: 1, fontWeight: "600" },
});
