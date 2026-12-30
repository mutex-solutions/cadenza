import { Pressable, StyleSheet, View } from "react-native";
import { Text, TextInput } from "../../ui/Text";
import { clipSearch, GROUP_OPTIONS, looksLikeLink, type GroupBy } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { MONO, useTheme } from "../../theme";
import { useShape } from "../../ui/shape";
import { Icon } from "../../ui/Icon";
import { useTextScale } from "../../ui/useLargeText";

/** From here on Group by goes below the search: beside it only two letters of what you type would show. */
const BELOW = 2;

/** The search box with Group by beside it. Pasting a link offers to open it; the app never reads the clipboard itself. */
export function SearchBox(props: {
  value: string;
  onChange: (q: string) => void;
  groupBy: GroupBy;
  onGroup: () => void;
  onOpenLink: (text: string) => void;
}) {
  const { colors } = useTheme();
  const shape = useShape();
  const group = GROUP_OPTIONS.find((g) => g.id === props.groupBy)?.label ?? "";
  const link = looksLikeLink(props.value);
  const below = useTextScale() >= BELOW;
  return (
    <View style={styles.wrap}>
      <View style={[styles.line, below && styles.below]}>
        <View
          testID="search-box"
          style={[
            styles.box,
            below && styles.whole,
            shape.ruled
              ? { borderWidth: 0, borderBottomWidth: 1.5, borderColor: colors.ink, borderRadius: 0, backgroundColor: "transparent" }
              : {
                  borderColor: colors.lineStrong,
                  backgroundColor: shape.style === "terminal" ? colors.sheet : colors.sheet2,
                  borderRadius: shape.searchRadius,
                },
          ]}
        >
          <Icon name="search" size={20} color={colors.muted} />
          <TextInput
            testID="search"
            value={props.value}
            // A link is opened whole.
            onChangeText={(text) => props.onChange(looksLikeLink(text) ? text : clipSearch(text))}
            placeholder={S.library.searchHint}
            placeholderTextColor={colors.muted}
            accessibilityLabel={S.library.search}
            autoCapitalize="none"
            autoCorrect={false}
            returnKeyType="search"
            clearButtonMode="while-editing"
            selectionColor={colors.accent}
            onSubmitEditing={() => link && props.onOpenLink(props.value)}
            style={[styles.input, { color: colors.text }]}
          />
        </View>
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`${S.library.groupBy}: ${group}`}
          onPress={props.onGroup}
          style={({ pressed }) => [
            styles.group,
            { borderColor: colors.lineStrong, backgroundColor: pressed ? colors.surface : colors.sheet },
          ]}
        >
          <Icon name="sort" size={18} color={colors.text} />
          <Text style={[styles.groupText, { color: colors.text }]}>{group}</Text>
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
  wrap: { paddingHorizontal: 16, paddingTop: 16 },
  line: { flexDirection: "row", gap: 8 },
  below: { flexWrap: "wrap" },
  whole: { flexBasis: "100%" },
  box: {
    flex: 1,
    flexDirection: "row",
    alignItems: "center",
    gap: 10,
    minHeight: 46,
    borderWidth: 1,
    borderRadius: 4,
    paddingHorizontal: 14,
  },
  input: { flex: 1, minHeight: 44, fontFamily: MONO, fontSize: 17, padding: 0 },
  group: { flexDirection: "row", alignItems: "center", gap: 6, minHeight: 46, borderWidth: 1, borderRadius: 8, paddingHorizontal: 12 },
  groupText: { fontFamily: MONO, fontSize: 13 },
  linkRow: { minHeight: 44, justifyContent: "center" },
  link: { fontFamily: MONO, fontSize: 14, fontWeight: "700" },
});
