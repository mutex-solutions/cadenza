import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { shortAgo, sourceHint } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { useNewDrafts } from "./useNewDrafts";

const UNTITLED = "Untitled canvas";

/** A draft row at the top of the library: an unpublished new canvas whose name has the query; tap goes on writing. */
export function DraftRows(props: { now: number; again?: number; query?: string }) {
  const { colors } = useTheme();
  const { nav, sources } = useShell();
  const query = (props.query ?? "").trim().toLowerCase();
  const drafts = useNewDrafts(props.again ?? 0).filter((d) => (d.title.trim() || UNTITLED).toLowerCase().includes(query));
  const list = sources.list ?? [];
  /** With several sources, two drafts of the same name are told apart by where they are. */
  const place = (id: string) => {
    const s = list.length > 1 ? list.find((x) => x.id === id) : undefined;
    if (!s) return "";
    const at = sourceHint(list, s);
    return ` in ${s.name}${at ? ` (${at})` : ""}`;
  };
  if (!drafts.length) return null;
  return (
    <View style={[styles.group, { borderColor: colors.lineStrong, backgroundColor: colors.sheet }]}>
      {drafts.map(({ sourceId, id, title, updatedAt, unsaved }, i) => (
        <Pressable
          key={`${sourceId}/${id ?? ""}`}
          testID={`draft-${id ?? "unsaved"}`}
          accessibilityRole="button"
          accessibilityLabel={`${title.trim() || UNTITLED}, draft${place(sourceId)}, not published${unsaved ? ", only on this phone, not saved yet" : ""}`}
          onPress={() => nav({ type: "push", screen: { name: "canvas", source: sourceId, ...(id ? { draft: id } : {}) } })}
          style={({ pressed }) => [
            styles.row,
            i > 0 && { borderTopWidth: StyleSheet.hairlineWidth, borderTopColor: colors.line },
            pressed && { backgroundColor: colors.sheet2 },
          ]}
        >
          <View style={[styles.pen, { backgroundColor: colors.accentSoft }]}>
            <Icon name="pen" size={16} color={colors.accentInk} />
          </View>
          <View style={styles.text}>
            <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
              {title.trim() || UNTITLED}
            </Text>
            <Text style={[styles.small, { color: colors.muted }]}>Draft{place(sourceId)} · not published</Text>
            <View style={styles.meta}>
              <Icon name="lock" size={14} color={colors.muted} />
              <Text style={[styles.small, { color: colors.muted }]}>
                {unsaved ? "Only on this phone · not saved yet" : `Only you · saved ${shortAgo(updatedAt, props.now)}`}
              </Text>
            </View>
          </View>
        </Pressable>
      ))}
    </View>
  );
}

const styles = StyleSheet.create({
  group: { marginHorizontal: 16, marginTop: 10, borderWidth: 1, borderRadius: 4, overflow: "hidden" },
  row: { flexDirection: "row", alignItems: "center", gap: 12, padding: 14 },
  pen: { width: 32, height: 32, borderRadius: 8, alignItems: "center", justifyContent: "center" },
  text: { flex: 1, minWidth: 0 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, fontWeight: "600" },
  small: { fontFamily: MONO, fontSize: 12.5, lineHeight: 18 },
  meta: { flexDirection: "row", alignItems: "center", gap: 5, marginTop: 2 },
});
