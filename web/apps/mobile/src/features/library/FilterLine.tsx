import { Pressable, ScrollView, StyleSheet, Text, View } from "react-native";
import {
  EMPTY_FILTER,
  filterCount,
  sourceFilterTags,
  removeSourceTag,
  resultLine,
  type FilterNames,
  type LibraryFilter,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Chip } from "../../ui/Chip";
import { MONO, useTheme } from "../../theme";

/**
 * The filter line (R91): Needs you · ★ · Filter ▾, one row that never wraps,
 * and while filtering the line that says what is shown, each filter with ×,
 * and Clear (plan §5.1).
 */
export function FilterLine(props: {
  filter: LibraryFilter;
  needsYou: number;
  starred: number;
  shown: number;
  total: number;
  names: FilterNames;
  onChange: (f: LibraryFilter) => void;
  onOpenFilter: () => void;
}) {
  const { colors } = useTheme();
  const f = props.filter;
  const n = filterCount(f);
  const line = resultLine(f, props.shown, props.total);
  return (
    <View>
      <ScrollView horizontal showsHorizontalScrollIndicator={false} contentContainerStyle={styles.chips}>
        {props.needsYou || f.need ? (
          <Chip
            testID="chip-need"
            label={S.library.needsYou}
            count={props.needsYou}
            pressed={f.need}
            accessibilityLabel={`Needs you, ${props.needsYou}`}
            onPress={() => props.onChange({ ...f, need: !f.need })}
          />
        ) : null}
        {props.starred || f.star ? (
          <Chip
            label="★"
            count={props.starred}
            pressed={f.star}
            accessibilityLabel={`Starred, ${props.starred}`}
            onPress={() => props.onChange({ ...f, star: !f.star })}
          />
        ) : null}
        <Chip
          testID="chip-filter"
          label={n ? `${S.library.filter} ${n} ▾` : `${S.library.filter} ▾`}
          pressed={n > 0}
          menu
          accessibilityLabel={n ? `${S.library.filter}, ${n} set` : S.library.filter}
          onPress={props.onOpenFilter}
        />
      </ScrollView>
      {line ? (
        <View style={styles.result} accessibilityLiveRegion="polite">
          <Text style={[styles.count, { color: colors.text2 }]}>{line}</Text>
          {sourceFilterTags(f, props.names).map((t) => (
            <Pressable
              key={t.key}
              accessibilityRole="button"
              accessibilityLabel={`Remove ${t.label}`}
              onPress={() => props.onChange(removeSourceTag(f, t.key))}
              style={[styles.tag, { borderColor: colors.line }]}
            >
              <Text style={[styles.tagText, { color: colors.text }]}>{t.label} ×</Text>
            </Pressable>
          ))}
          <Pressable accessibilityRole="button" onPress={() => props.onChange(EMPTY_FILTER)} style={styles.clearHit}>
            <Text style={[styles.clear, { color: colors.accentInk }]}>{S.library.clear}</Text>
          </Pressable>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  chips: { gap: 6, paddingHorizontal: 14, paddingVertical: 8 },
  result: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", gap: 6, paddingHorizontal: 14, paddingBottom: 6 },
  count: { fontFamily: MONO, fontSize: 13 },
  tag: { borderWidth: 1, borderRadius: 4, paddingHorizontal: 8, minHeight: 44, justifyContent: "center" },
  tagText: { fontFamily: MONO, fontSize: 12 },
  clear: { fontFamily: MONO, fontSize: 13, fontWeight: "700", paddingHorizontal: 8, minHeight: 44, justifyContent: "center" },
  clearHit: { minHeight: 44, justifyContent: "center" },
});
