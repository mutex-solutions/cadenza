import { useEffect, useMemo, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { shortAgo, sourceHint } from "@cadenza/app-state";
import type { DraftSummary } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { onCanvasSaved } from "../canvas/unsavedCanvases";

/** A draft of a new canvas and the source it waits on. */
interface SourceDraft {
  sourceId: string;
  draft: DraftSummary;
}

/**
 * Drafts of new canvases on every signed-in source, newest first, loaded again when `again` changes; a draft of a
 * published canvas opens from the canvas. A source that can't be reached keeps the ones it had.
 */
function useNewDrafts(again: number): SourceDraft[] {
  const { sources } = useShell();
  const conns = useMemo(() => sources.conns ?? {}, [sources.conns]);
  const [list, setList] = useState<SourceDraft[]>([]);
  const [saves, setSaves] = useState(0);
  useEffect(() => onCanvasSaved(() => setSaves((n) => n + 1)), []);
  useEffect(() => {
    let live = true;
    const ids = Object.keys(conns).filter((id) => conns[id]?.signedIn);
    void Promise.all(
      ids.map((id) =>
        (conns[id]?.client.call("drafts") ?? Promise.resolve({ drafts: [] as DraftSummary[] })).then(
          (r) => (r?.drafts ?? []).filter((d) => !d.artifact_id).map((draft) => ({ sourceId: id, draft })),
          () => id,
        ),
      ),
    ).then((all) => {
      if (!live) return;
      setList((had) =>
        all
          .flatMap((got) => (typeof got === "string" ? had.filter((d) => d.sourceId === got) : got))
          .sort((a, b) => b.draft.updated_at - a.draft.updated_at),
      );
    });
    return () => {
      live = false;
    };
  }, [conns, saves, again]);
  return list;
}

/** A draft row at the top of the library: an unpublished new canvas; tap goes on writing. */
export function DraftRows(props: { now: number; again?: number }) {
  const { colors } = useTheme();
  const { nav, sources } = useShell();
  const drafts = useNewDrafts(props.again ?? 0);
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
      {drafts.map(({ sourceId, draft }, i) => (
        <Pressable
          key={`${sourceId}/${draft.id}`}
          testID={`draft-${draft.id}`}
          accessibilityRole="button"
          accessibilityLabel={`${draft.title.trim() || "Untitled canvas"}, draft${place(sourceId)}, not published`}
          onPress={() => nav({ type: "push", screen: { name: "canvas", source: sourceId, draft: draft.id } })}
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
              {draft.title.trim() || "Untitled canvas"}
            </Text>
            <Text style={[styles.small, { color: colors.muted }]}>Draft{place(sourceId)} · not published</Text>
            <View style={styles.meta}>
              <Icon name="lock" size={14} color={colors.muted} />
              <Text style={[styles.small, { color: colors.muted }]}>Only you · saved {shortAgo(draft.updated_at, props.now)}</Text>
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
