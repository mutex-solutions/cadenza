import { Pressable, StyleSheet, Text, TextInput, View } from "react-native";
import { GROUP_OPTIONS, looksLikeLink, type GroupBy } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";

/**
 * The one search box (plan §5.1) with Group by beside it. Pasting a link
 * offers to open it (R46); the app never reads the clipboard on its own.
 */
export function SearchBox(props: {
  value: string;
  onChange: (q: string) => void;
  groupBy: GroupBy;
  onGroup: () => void;
  onOpenLink: (text: string) => void;
}) {
  const { colors } = useTheme();
  const group = GROUP_OPTIONS.find((g) => g.id === props.groupBy)?.label ?? "";
  const link = looksLikeLink(props.value);
  return (
    <View style={styles.wrap}>
      <View style={styles.line}>
        <TextInput
          testID="search"
          value={props.value}
          onChangeText={props.onChange}
          placeholder={S.library.search}
          placeholderTextColor={colors.muted}
          accessibilityLabel={S.library.search}
          autoCapitalize="none"
          autoCorrect={false}
          returnKeyType="search"
          onSubmitEditing={() => link && props.onOpenLink(props.value)}
          style={[styles.input, { color: colors.text, borderColor: colors.line, backgroundColor: colors.sheet }]}
        />
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`${S.library.groupBy}: ${group}`}
          onPress={props.onGroup}
          style={({ pressed }) => [styles.group, { borderColor: colors.line, backgroundColor: pressed ? colors.surface : colors.sheet }]}
        >
          <Text style={[styles.groupText, { color: colors.text }]}>≡ {group}</Text>
        </Pressable>
      </View>
      {link ? (
        <Pressable
          testID="open-pasted-link"
          accessibilityRole="button"
          onPress={() => props.onOpenLink(props.value)}
          style={styles.linkRow}
        >
          <Text style={[styles.link, { color: colors.accentInk }]}>Open this link</Text>
        </Pressable>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  wrap: { paddingHorizontal: 14, gap: 6 },
  line: { flexDirection: "row", gap: 6 },
  input: { flex: 1, minHeight: 48, borderWidth: 1, borderRadius: 4, paddingHorizontal: 12, fontFamily: MONO, fontSize: 15 },
  group: { minHeight: 48, borderWidth: 1, borderRadius: 4, paddingHorizontal: 12, justifyContent: "center" },
  groupText: { fontFamily: MONO, fontSize: 13 },
  linkRow: { minHeight: 44, justifyContent: "center" },
  link: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
});
