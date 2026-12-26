import { Pressable, StyleSheet, View } from "react-native";
import { topLine, type Membership } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../../theme";
import { Icon } from "../../../ui/Icon";
import { Text } from "../../../ui/Text";
import { useLargeText } from "../../../ui/useLargeText";

/**
 * At the top of somebody else's artifact: whose it is, what you may do and how many are in it. A tap shows who is in it. Only a long name is
 * shortened; with large text what you may do goes under it.
 */
export function MemberLine({ member, count = 1, onPress }: { member: Membership; count?: number; onPress: () => void }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const { whose, may } = topLine(member);
  const people = count > 1 ? S.member.count(count) : "";
  const countLine = people && ` ·\u00a0${people.replace(" ", "\u00a0")}`;
  return (
    <Pressable
      testID="member-line"
      accessibilityRole="button"
      accessibilityLabel={[whose, may, people].filter(Boolean).join(", ")}
      onPress={onPress}
      style={({ pressed }) => [styles.line, { opacity: pressed ? 0.6 : 1 }]}
    >
      <Icon name="users" size={16} color={colors.text2} />
      <View style={large ? styles.under : styles.beside}>
        <Text testID="member-name" numberOfLines={1} style={[styles.text, styles.whose, { color: colors.text }]}>
          {whose}
        </Text>
        <Text style={[styles.text, { color: colors.text2 }]}>{`${large ? "" : " · "}${may}${countLine}`}</Text>
      </View>
      <Icon name="chev" size={16} color={colors.muted} />
    </Pressable>
  );
}

const styles = StyleSheet.create({
  line: { flexDirection: "row", alignItems: "center", alignSelf: "flex-start", maxWidth: "100%", gap: 8, minHeight: 44 },
  beside: { flexShrink: 1, flexDirection: "row" },
  under: { flexShrink: 1 },
  text: { flexShrink: 0, fontFamily: MONO, fontSize: 14, lineHeight: 21 },
  whose: { flexShrink: 1, fontWeight: "600" },
});
