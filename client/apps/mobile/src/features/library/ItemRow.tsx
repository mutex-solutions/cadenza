import { memo, type ComponentRef, type Ref } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import {
  accessLabel,
  agentLabel,
  archivedLine,
  fromLabel,
  isOriginal,
  lineParts,
  rowAccessibleLabel,
  rowLine,
  rowNeed,
  rowStatus,
  shortAgo,
  type RowItem,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { ArchivedLine } from "../../ui/ArchivedLine";
import { FermataIcon, Icon } from "../../ui/Icon";
import { haptics } from "../../native/haptics";
import { useShape } from "../../ui/shape";
import { useLargeText } from "../../ui/useLargeText";
import { Thumb, type ThumbKeeper } from "./Thumb";

/** Where a row sits in its group, for the group's rounded ends and the dashed lines between rows. */
export interface RowPlace {
  first: boolean;
  last: boolean;
}

const DONE: ReturnType<typeof rowStatus> = { text: S.library.done, needsYou: false, tone: "done" };

/** One artifact in the library; tap opens it, long-press opens its menu. */
export const ItemRow = memo(function ItemRow(props: {
  item: LibraryItem;
  sourceName?: string;
  /** "From Long", on a copy sent to you. */
  from?: string;
  selected?: boolean;
  /** What the new dot says to a screen reader; empty when there is no dot. */
  newLabel?: string;
  /** Answered while Needs you is on: it keeps its place, says Done, and still opens. */
  done?: boolean;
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
  const r = shape.groupRadius;
  const row = item as RowItem;
  // What waits for you, in the web's words (wants to read / publish too), else the thread's state.
  const need = props.done ? undefined : rowNeed(row);
  const base = props.done ? DONE : rowStatus(item, { showAgent: true });
  const status: typeof base = need ? { ...base, text: need.text, needsYou: true, tone: need.icon === "needs" ? "ask" : "read" } : base;
  const needIcon = need?.icon;
  const what = rowLine(row);
  const { from = "" } = props;
  // From somebody else: whose it is and what you may do, or who sent the copy, where your own says who can read it.
  const given = isOriginal(row) ? fromLabel(row) : from;
  const when = shortAgo(item.updated_at, props.now);
  // Who can read it, on your own work and on an agent's; a copy shared with you has no access line.
  const access = status.text ? "" : accessLabel(row);
  const pubBy = row.published_by;
  // The row reads as one element, so it says everything the icons and small lines show.
  const label = [
    rowAccessibleLabel({ ...item, title: item.title || "Untitled" }, status, props.now),
    given,
    props.sourceName,
    access,
    row.public && !pubBy ? "public" : "",
    pubBy ? `published by ${agentLabel(pubBy.agent)}` : "",
    props.newLabel,
  ]
    .filter(Boolean)
    .join(", ");
  const flagColor = status.needsYou ? colors.accentInk : status.tone === "done" ? colors.good : colors.muted;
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
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityHint="Long-press for more"
        accessibilityState={{ selected: !!props.selected }}
        accessibilityActions={[{ name: "longpress", label: "More" }]}
        onAccessibilityAction={(e) => e.nativeEvent.actionName === "longpress" && props.onMenu(item)}
        onPress={() => props.onOpen(item)}
        onLongPress={() => {
          haptics.press();
          props.onMenu(item);
        }}
        delayLongPress={380}
        style={({ pressed }) => [styles.row, { backgroundColor: props.selected || pressed ? colors.sheet2 : "transparent" }]}
      >
        {props.selected ? <View style={[styles.selBar, { backgroundColor: colors.ink }]} /> : null}
        {shape.needBar && status.needsYou && !props.selected ? <View style={[styles.selBar, { backgroundColor: colors.accent }]} /> : null}
        <View style={styles.text}>
          <View style={styles.titleRow}>
            {props.newLabel ? <NewDot /> : null}
            <Text numberOfLines={2} style={[styles.title, styles.titleText, { color: colors.text, fontWeight: shape.rowWeight }]}>
              {item.title || "Untitled"}
            </Text>
          </View>
          {what || props.sourceName ? (
            <Text style={[styles.kind, { color: colors.muted }]}>{[what, props.sourceName].filter(Boolean).join(" · ")}</Text>
          ) : null}
          <View style={styles.meta}>
            {status.text ? (
              <View style={styles.flag}>
                {status.tone === "ask" ? <FermataIcon size={15} color={flagColor} /> : null}
                {status.tone === "read" ? (
                  <Icon name={needIcon === "share" || needIcon === "users" ? needIcon : "key"} size={15} color={flagColor} />
                ) : null}
                {status.tone === "done" ? <Icon name="check" size={15} color={flagColor} strokeWidth={2.2} /> : null}
                <Text style={[styles.flagText, { color: flagColor }]}>{status.text}</Text>
              </View>
            ) : null}
            {given ? <GivenLine line={given} when={when} /> : null}
            {access ? (
              <View style={styles.flag} testID="row-access">
                <Icon name={row.access?.mode === "all" ? "users" : "lock"} size={14} color={colors.muted} />
                <Text style={[styles.when, { color: colors.muted }]}>{access}</Text>
              </View>
            ) : null}
            {given ? null : <Text style={[styles.when, { color: colors.muted }]}>{when}</Text>}
            {row.public && !pubBy ? (
              <View testID="row-public">
                <Icon name="globe" size={14} color={colors.muted} />
              </View>
            ) : null}
          </View>
          {pubBy ? (
            <View style={[styles.flag, styles.pubm]} testID="row-published-by">
              <Icon name="globe" size={14} color={colors.muted} />
              <Text style={[styles.when, { color: colors.muted }]}>
                Published by {agentLabel(pubBy.agent)} · {shortAgo(pubBy.at, props.now)}
              </Text>
            </View>
          ) : null}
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

/** Whose a row is, and its time: one line in which only the name is shortened. With large text what you may do goes under it. */
function GivenLine({ line, when }: { line: string; when: string }) {
  const { colors } = useTheme();
  const large = useLargeText();
  const [name, rest] = lineParts(line);
  const color = { color: colors.muted };
  const time = <Text style={[styles.when, styles.whole, color]}>{when}</Text>;
  return (
    <View style={[styles.flag, large && styles.flagLarge]}>
      <Icon name="users" size={14} color={colors.muted} />
      <View style={large ? styles.givenLarge : styles.given}>
        <Text testID="row-given" numberOfLines={1} style={[styles.when, color]}>
          {name}
        </Text>
        {large ? (
          <View style={styles.under}>
            {rest ? <Text style={[styles.when, color]}>{rest.slice(2)}</Text> : null}
            {time}
          </View>
        ) : rest ? (
          <Text style={[styles.when, styles.whole, color]}> {rest}</Text>
        ) : null}
      </View>
      {large ? null : <View style={styles.time}>{time}</View>}
    </View>
  );
}

/** The new mark: new activity. */
export function NewDot() {
  const { colors } = useTheme();
  return <View testID="new-dot" style={[styles.dot, { backgroundColor: colors.accent }]} />;
}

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
  row: { flexDirection: "row", alignItems: "center", gap: 14, padding: 14 },
  selBar: { position: "absolute", left: 0, top: 10, bottom: 10, width: 3, borderTopRightRadius: 3, borderBottomRightRadius: 3 },
  text: { flex: 1, minWidth: 0 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, fontWeight: "600" },
  titleRow: { flexDirection: "row", alignItems: "center", gap: 7 },
  titleText: { flexShrink: 1 },
  dot: { width: 8, height: 8, borderRadius: 4 },
  kind: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
  meta: { flexDirection: "row", flexWrap: "wrap", alignItems: "center", columnGap: 10, rowGap: 2, marginTop: 3 },
  flag: { flexDirection: "row", alignItems: "center", gap: 5, flexShrink: 1 },
  flagText: { fontFamily: MONO, fontSize: 13, lineHeight: 18, fontWeight: "600", flexShrink: 1 },
  when: { fontFamily: MONO, fontSize: 12, lineHeight: 16, flexShrink: 1 },
  whole: { flexShrink: 0 },
  flagLarge: { alignItems: "flex-start" },
  given: { flexDirection: "row", flexShrink: 1 },
  givenLarge: { flexShrink: 1 },
  under: { flexDirection: "row", flexWrap: "wrap", columnGap: 10 },
  time: { marginLeft: 5 },
  pubm: { marginTop: 3 },
  archived: { paddingHorizontal: 14, paddingBottom: 10 },
  ruled: { borderLeftWidth: 0, borderRightWidth: 0, marginHorizontal: 16 },
  shadow: { shadowColor: "#000", shadowOpacity: 0.06, shadowRadius: 12, shadowOffset: { width: 0, height: 4 }, elevation: 1 },
  dashClip: { height: 1, overflow: "hidden", marginLeft: 14 },
  dash: { height: 2, borderWidth: 1, borderStyle: "dashed" },
});
