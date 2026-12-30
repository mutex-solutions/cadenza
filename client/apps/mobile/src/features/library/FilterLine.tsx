import type { ReactNode } from "react";
import { Pressable, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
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
import { SidewaysArea } from "../../../modules/cadenza-sideways";
import { Chip } from "../../ui/Chip";
import { FermataIcon, Icon } from "../../ui/Icon";
import { useSpokenOnIOS } from "../../ui/spoken";
import { useLargeText } from "../../ui/useLargeText";
import { MONO, useTheme } from "../../theme";

/**
 * One line that scrolls sideways; with large text the chips wrap, so none is out of sight. A tap on a chip counts while
 * the keyboard is up for the search too: without "handled" the line takes it only to put the keyboard away.
 */
function Chips({ children }: { children: ReactNode }) {
  if (useLargeText())
    return (
      <View testID="chips-wrap" style={[styles.chips, styles.wrap]}>
        {children}
      </View>
    );
  return (
    <SidewaysArea>
      <ScrollView
        testID="chips"
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={styles.chips}
        keyboardShouldPersistTaps="handled"
      >
        {children}
      </ScrollView>
    </SidewaysArea>
  );
}

/**
 * The filter line (Needs you · ★ · Recent · Filter ▾) and, while filtering, what is shown with Clear.
 * Recent shows Recently viewed in place of the library; it hides while nothing was opened.
 */
export function FilterLine(props: {
  filter: LibraryFilter;
  needsYou: number;
  starred: number;
  shown: number;
  /** Left out while nobody can say it (loading, or signed out of every source): no count shows then. */
  total?: number;
  names: FilterNames;
  onChange: (f: LibraryFilter) => void;
  onOpenFilter: () => void;
  recent?: { count: number; showing: boolean; onToggle: () => void };
}) {
  const { colors } = useTheme();
  const f = props.filter;
  const n = filterCount(f);
  const line = resultLine(f, props.shown, props.total ?? 0);
  useSpokenOnIOS(props.total === undefined ? null : line);
  return (
    <View>
      <Chips>
        {props.needsYou || f.need ? (
          <Chip
            testID="chip-need"
            icon={(c) => <FermataIcon size={15} color={c} />}
            label={S.library.needsYou}
            count={props.needsYou}
            pressed={f.need}
            accessibilityLabel={`Needs you, ${props.needsYou}`}
            onPress={() => props.onChange({ ...f, need: !f.need })}
          />
        ) : null}
        {props.starred || f.star ? (
          <Chip
            icon={(c) => <Icon name="star" size={16} color={c === colors.accent ? colors.text : c} />}
            count={props.starred}
            pressed={f.star}
            accessibilityLabel={`Starred, ${props.starred}`}
            onPress={() => props.onChange({ ...f, star: !f.star })}
          />
        ) : null}
        {props.recent && (props.recent.count || props.recent.showing) ? (
          <Chip
            testID="chip-recent"
            icon={(c) => <Icon name="clock" size={16} color={c} />}
            label={S.library.recentChip}
            count={props.recent.count}
            pressed={props.recent.showing}
            accessibilityLabel={`${S.library.recent}, ${props.recent.count}`}
            onPress={props.recent.onToggle}
          />
        ) : null}
        <Chip
          testID="chip-filter"
          label={n ? `${S.library.filter} ${n}` : S.library.filter}
          trailing={(c) => <Icon name="down" size={16} color={c} />}
          pressed={n > 0}
          menu
          accessibilityLabel={n ? `${S.library.filter}, ${n} set` : S.library.filter}
          onPress={props.onOpenFilter}
        />
      </Chips>
      {line ? (
        <View testID="filter-result" style={styles.result} accessibilityLiveRegion="polite">
          {props.total === undefined ? null : <Text style={[styles.count, { color: colors.text2 }]}>{line}</Text>}
          {sourceFilterTags(f, props.names).map((t) => (
            <Pressable
              key={t.key}
              accessibilityRole="button"
              accessibilityLabel={`Remove ${t.label}`}
              onPress={() => props.onChange(removeSourceTag(f, t.key))}
              hitSlop={{ top: 6, bottom: 6, left: 4, right: 4 }}
              style={[styles.tag, { borderColor: colors.line }]}
            >
              <Text style={[styles.tagText, { color: colors.text }]}>{t.label} ×</Text>
            </Pressable>
          ))}
          <Pressable
            accessibilityRole="button"
            onPress={() => props.onChange(EMPTY_FILTER)}
            hitSlop={{ top: 6, bottom: 6, left: 4, right: 4 }}
            style={styles.clearHit}
          >
            <Text style={[styles.clear, { color: colors.accentInk }]}>{S.libraryLater.clear}</Text>
          </Pressable>
        </View>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({
  chips: { gap: 8, paddingHorizontal: 16, paddingTop: 12, paddingBottom: 4 },
  wrap: { flexDirection: "row", flexWrap: "wrap" },
  result: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    rowGap: 6,
    columnGap: 10,
    paddingHorizontal: 16,
    paddingTop: 6,
    // The first row of the list follows at once, without a heading between.
    paddingBottom: 10,
  },
  count: { fontFamily: MONO, fontSize: 13 },
  tag: { borderWidth: 1, borderRadius: 4, paddingHorizontal: 8, minHeight: 32, justifyContent: "center" },
  tagText: { fontFamily: MONO, fontSize: 12 },
  clear: { fontFamily: MONO, fontSize: 13, fontWeight: "700" },
  // No room at its sides: on a line of its own it begins where the text above it does.
  clearHit: { minHeight: 32, justifyContent: "center" },
});
