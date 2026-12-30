import { memo, type ComponentRef, type Ref } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { archivedLine, rowFacts, type RowItem } from "@cadenza/app-state";
import { drawingNotice } from "@cadenza/app-state/drawingNotice";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { ArchivedLine } from "../../ui/ArchivedLine";
import { onHold } from "../../ui/hold";
import { Icon } from "../../ui/Icon";
import { useShape } from "../../ui/shape";
import { useLargeText, useVeryLargeText } from "../../ui/useLargeText";
import { RowFactLines } from "./RowFactLines";
import { Thumb, type ThumbKeeper } from "./Thumb";

/** Where a row sits in its group, for the group's rounded ends and the dashed lines between rows. */
export interface RowPlace {
  first: boolean;
  last: boolean;
}

/** One artifact in the library; tap opens it, long-press opens its menu. */
export const ItemRow = memo(function ItemRow(props: {
  item: LibraryItem;
  sourceName?: string;
  /** A namesake’s address needs its own line: other details can disappear at large text sizes. */
  sourceLine?: string;
  /** Who sent a copy, where the server's rows don't say it. */
  from?: string;
  selected?: boolean;
  /** What the new dot says to a screen reader; empty when there is no dot. */
  newLabel?: string;
  /** What the headings above it say already. */
  said?: string;
  /** Answered while Needs you is on: it keeps its place, says Done, and still opens. */
  done?: boolean;
  /** Its link leads nowhere: it only has its menu. */
  plain?: boolean;
  place: RowPlace;
  now: number;
  /** The row's source's kept thumbnails, so its picture shows without the source. */
  thumbs?: ThumbKeeper;
  /** The part a screen reader stops at. */
  rowRef?: Ref<ComponentRef<typeof View>>;
  onOpen: (item: LibraryItem) => void;
  onMenu: (item: LibraryItem) => void;
  /** Brings back what an agent archived. */
  onRestore?: (item: LibraryItem) => void;
}) {
  const { colors } = useTheme();
  const { item, place } = props;
  const shape = useShape();
  const large = useLargeText();
  const below = useVeryLargeText();
  const r = shape.groupRadius;
  const facts = rowFacts(item as RowItem, {
    now: props.now,
    newLabel: props.newLabel,
    done: props.done,
    said: props.said,
    source: props.sourceName,
    sender: props.from,
    notice: item.kind === "drawing" && item.files?.count === 1 ? drawingNotice(item.from ? undefined : item.agent) : "",
  });
  return (
    <View
      style={[
        styles.frame,
        {
          borderColor: shape.style === "terminal" ? colors.lineStrong : colors.line,
          backgroundColor: shape.ruled ? "transparent" : colors.sheet,
        },
        place.first && [styles.top, { borderTopLeftRadius: r, borderTopRightRadius: r }],
        place.last && [styles.bottom, { borderBottomLeftRadius: r, borderBottomRightRadius: r }],
        // Red Pencil: no box, an ink rule over the group and a line under it.
        shape.ruled && styles.ruled,
        shape.ruled && place.first && { borderTopWidth: 1.5, borderTopColor: colors.ink },
        shape.ruled && place.last && { borderBottomColor: colors.line },
        shape.shadow && styles.shadow,
      ]}
    >
      <Pressable
        ref={props.rowRef}
        testID={`row-${item.id}`}
        accessibilityRole={props.plain ? "text" : "button"}
        accessibilityLabel={props.sourceLine ? `${facts.label}, ${props.sourceLine}` : facts.label}
        accessibilityState={{ selected: !!props.selected }}
        onPress={props.plain ? undefined : () => props.onOpen(item)}
        {...onHold(() => props.onMenu(item))}
        style={({ pressed }) => [styles.row, { backgroundColor: props.selected || pressed ? colors.sheet2 : "transparent" }]}
      >
        {props.selected ? <View style={[styles.selBar, { backgroundColor: colors.ink }]} /> : null}
        {shape.needBar && facts.wait?.tone === "need" && !props.selected ? (
          <View style={[styles.selBar, { backgroundColor: colors.accent }]} />
        ) : null}
        <View style={styles.text}>
          <View style={[styles.titleRow, below && styles.wrap]}>
            {/* Large text: as many lines as it needs, so that two titles never read the same. */}
            <Title
              numberOfLines={large ? undefined : 2}
              style={[styles.title, styles.titleText, below && styles.whole, { color: colors.text, fontWeight: shape.rowWeight }]}
            >
              {item.title || "Untitled"}
            </Title>
            {facts.starred ? (
              <View testID="row-star" style={styles.star}>
                <Icon name="star" size={14} color={colors.warn} fill={colors.warn} />
              </View>
            ) : null}
            <Text style={[styles.when, { color: colors.muted }]}>{facts.when}</Text>
          </View>
          <RowFactLines facts={facts} />
          {props.sourceLine ? <Text style={[styles.when, { color: colors.muted }]}>{props.sourceLine}</Text> : null}
        </View>
        <Thumb item={item} thumbs={props.thumbs} />
      </Pressable>
      {item.archived_by && props.onRestore ? (
        <View style={styles.archived}>
          <ArchivedLine
            text={archivedLine(item.archived_by, props.now)}
            title={item.title || "Untitled"}
            onRestore={() => props.onRestore?.(item)}
            testID={`archived-${item.id}`}
          />
        </View>
      ) : null}
      {place.last ? null : <DashedLine color={colors.line} />}
    </View>
  );
});

/** The dashed line between rows in the Terminal style. */
function DashedLine(props: { color: string }) {
  return (
    <View style={styles.dashClip}>
      <View style={[styles.dash, { borderColor: props.color }]} />
    </View>
  );
}

const styles = StyleSheet.create({
  frame: { marginHorizontal: 16, borderLeftWidth: 1, borderRightWidth: 1, overflow: "hidden" },
  top: { borderTopWidth: 1, borderTopLeftRadius: 4, borderTopRightRadius: 4 },
  bottom: { borderBottomWidth: 1, borderBottomLeftRadius: 4, borderBottomRightRadius: 4 },
  row: { flexDirection: "row", alignItems: "flex-start", gap: 14, padding: 14 },
  selBar: { position: "absolute", left: 0, top: 10, bottom: 10, width: 3, borderTopRightRadius: 3, borderBottomRightRadius: 3 },
  text: { flex: 1, minWidth: 0 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, fontWeight: "600" },
  titleRow: { flexDirection: "row", alignItems: "baseline", gap: 10 },
  titleText: { flex: 1 },
  wrap: { flexWrap: "wrap" },
  whole: { flexBasis: "100%" },
  star: { alignSelf: "flex-start", marginTop: 3 },
  when: { fontFamily: MONO, fontSize: 12, lineHeight: 16 },
  archived: { paddingHorizontal: 14, paddingBottom: 10 },
  ruled: { borderLeftWidth: 0, borderRightWidth: 0, marginHorizontal: 16 },
  shadow: { shadowColor: "#000", shadowOpacity: 0.06, shadowRadius: 12, shadowOffset: { width: 0, height: 4 }, elevation: 1 },
  dashClip: { height: 1, overflow: "hidden", marginLeft: 14 },
  dash: { height: 2, borderWidth: 1, borderStyle: "dashed" },
});
