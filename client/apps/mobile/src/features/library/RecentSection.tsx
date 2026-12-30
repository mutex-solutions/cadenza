import { useState, type ComponentRef, type Ref } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import {
  recentItem,
  recentLabel,
  recentLine,
  recentMatching,
  recentSource,
  recentTitle,
  recentWhen,
  rowNewLabel,
  type RecentEntry,
  type SourceLibrary,
} from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { onHold } from "../../ui/hold";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { LinkButton } from "../../ui/LinkButton";
import { MenuSheet } from "../../ui/MenuSheet";
import { useShape } from "../../ui/shape";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";
import { useLargeText } from "../../ui/useLargeText";
import { EmptyState } from "./EmptyState";
import { NewDot } from "./RowFactLines";

const KIND_ICON: Record<RecentEntry["kind"], IconName> = { artifact: "canvas", public: "globe", shared: "users" };

/** Recently viewed: what this phone opened, newest first; tap opens it again, × removes it, holding a row offers both, Clear all removes all. */
export function RecentSection(props: {
  entries: RecentEntry[];
  libs: SourceLibrary[];
  query: string;
  now: number;
  /** The ref for an entry's row, by its address. */
  rowRef?: (url: string) => Ref<ComponentRef<typeof View>> | undefined;
  onOpen: (e: RecentEntry) => void;
  onRemove: (e: RecentEntry) => void;
  onClear: () => void;
}) {
  const { colors } = useTheme();
  const [held, setHeld] = useState<RecentEntry | null>(null);
  const shape = useShape();
  const large = useLargeText();
  // Every source of this phone, also one a filter leaves out of the rows: a namesake among them needs its address.
  const { list } = useShell().sources;
  const sources = list?.length ? list : props.libs.map((l) => l.source);
  const shown = recentMatching(props.entries, props.query);
  const q = props.query.trim();
  const r = shape.groupRadius;
  return (
    <View testID="recent">
      <View style={styles.head}>
        <Text accessibilityRole="header" style={[styles.heading, { color: colors.text }]}>
          {S.library.recent}
        </Text>
        {props.entries.length ? <LinkButton label={S.libraryLater.recentClearAll} onPress={props.onClear} /> : null}
      </View>
      {shown.length === 0 ? (
        <EmptyState
          testID="recent-empty"
          title={q ? `${S.libraryLater.recentNoMatch(q)}.` : `${S.libraryLater.recentEmpty}.`}
          body={q ? "" : S.libraryLater.recentEmptyHint}
        />
      ) : (
        shown.map((e, i) => {
          const entry = recentSource(e, sources);
          const items =
            e.kind === "artifact" ? props.libs.find((l) => l.source.id === e.source)?.items : props.libs.flatMap((l) => l.items);
          const item = items ? recentItem(e, items) : undefined;
          const newLabel = item ? rowNewLabel(item, props.entries, e.source ?? "") : "";
          const first = i === 0;
          const last = i === shown.length - 1;
          return (
            <View
              key={e.url}
              style={[
                styles.frame,
                {
                  borderColor: shape.style === "terminal" ? colors.lineStrong : colors.line,
                  backgroundColor: shape.ruled ? "transparent" : colors.sheet,
                },
                first && { borderTopWidth: 1, borderTopLeftRadius: r, borderTopRightRadius: r },
                last && { borderBottomWidth: 1, borderBottomLeftRadius: r, borderBottomRightRadius: r },
                !last && { borderBottomWidth: StyleSheet.hairlineWidth },
              ]}
            >
              <Pressable
                ref={props.rowRef?.(e.url)}
                testID={`recent-${i}`}
                accessibilityRole="button"
                accessibilityLabel={recentLabel(entry, props.now, newLabel)}
                onPress={() => props.onOpen(e)}
                {...onHold(() => setHeld(e))}
                style={({ pressed }) => [styles.row, { backgroundColor: pressed ? colors.sheet2 : "transparent" }]}
              >
                <Icon name={KIND_ICON[e.kind]} size={18} color={colors.muted} />
                <View style={styles.text}>
                  <View style={styles.titleRow}>
                    {newLabel ? <NewDot /> : null}
                    <Title
                      numberOfLines={large ? undefined : 2}
                      style={[styles.title, { color: colors.text, fontWeight: shape.rowWeight }]}
                    >
                      {recentTitle(e)}
                    </Title>
                  </View>
                  <Text style={[styles.line, { color: colors.muted }]}>{recentLine(entry)}</Text>
                  <Text style={[styles.when, { color: colors.muted }]}>{recentWhen(e, props.now)}</Text>
                </View>
              </Pressable>
              <Pressable
                accessibilityRole="button"
                accessibilityLabel={S.libraryLater.recentRemove(entry === e ? recentTitle(e) : `${recentTitle(e)}, ${entry.where}`)}
                onPress={() => props.onRemove(e)}
                hitSlop={4}
                style={({ pressed }) => [styles.remove, { opacity: pressed ? 0.6 : 1 }]}
              >
                <Icon name="close" size={18} color={colors.muted} />
              </Pressable>
            </View>
          );
        })
      )}
      <MenuSheet
        visible={held !== null}
        title={held ? recentTitle(held) : ""}
        onClose={() => setHeld(null)}
        testID="recent-menu"
        items={
          held
            ? [
                { icon: "canvas", label: "Open", run: () => props.onOpen(held) },
                { icon: "x", label: "Remove", hint: "Only from Recently viewed", run: () => props.onRemove(held) },
              ]
            : []
        }
      />
    </View>
  );
}

const styles = StyleSheet.create({
  head: {
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    justifyContent: "space-between",
    paddingTop: 18,
    paddingBottom: 6,
    paddingHorizontal: 16,
  },
  heading: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500" },
  frame: { marginHorizontal: 16, borderLeftWidth: 1, borderRightWidth: 1, overflow: "hidden", flexDirection: "row", alignItems: "center" },
  row: { flex: 1, flexDirection: "row", alignItems: "flex-start", gap: 12, paddingVertical: 14, paddingLeft: 14 },
  text: { flex: 1, minWidth: 0 },
  titleRow: { flexDirection: "row", alignItems: "center", gap: 7 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, flex: 1 },
  line: { fontFamily: MONO, fontSize: 13, lineHeight: 20 },
  when: { fontFamily: MONO, fontSize: 12, lineHeight: 16, marginTop: 3 },
  remove: { width: 44, height: 44, alignItems: "center", justifyContent: "center", marginRight: 4 },
});
