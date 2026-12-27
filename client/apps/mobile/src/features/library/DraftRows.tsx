import { useEffect, useLayoutEffect, useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { shortAgo, sourceHint } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { draftRowWords, shownDrafts } from "../../lib/notes/rows";
import { PHONE } from "../../lib/notes/store";
import { sourceHasNotes } from "../../native/notePrefs";
import { MONO, useTheme } from "../../theme";
import { onHold } from "../../ui/hold";
import { Icon } from "../../ui/Icon";
import { usePhoneNotes } from "../note/usePhoneNotes";
import { DraftSheets, type Held, type Written } from "./DraftSheets";
import { useNewDrafts } from "./useNewDrafts";
import { useOpenOn } from "./useOpenOn";

/** The sources among `ids` (joined by a space) whose canvases save themselves: nothing there is called a draft. */
function useNoteSources(ids: string): ReadonlySet<string> {
  const { sources } = useShell();
  const [has, setHas] = useState<ReadonlySet<string>>(new Set());
  useEffect(() => {
    let live = true;
    const asked = ids.split(" ").filter(Boolean);
    void Promise.all(
      asked.map(async (id) => {
        const client = sources.conns[id]?.client;
        return !!client && (await sourceHasNotes(id, client).catch(() => false));
      }),
    ).then((yes) => live && setHas(new Set(asked.filter((_, i) => yes[i]))));
    return () => {
      live = false;
    };
  }, [ids, sources.conns]);
  return has;
}

/** The drafts whose text has the words of the query, as "source/draft": a source before 0.3.15 names none. */
function useFoundDrafts(q: string): ReadonlySet<string> {
  const { sources } = useShell();
  const [found, setFound] = useState<{ q: string; ids: ReadonlySet<string> }>({ q: "", ids: new Set() });
  useEffect(() => {
    if (!q) return;
    let live = true;
    const timer = setTimeout(() => {
      const signedIn = Object.entries(sources.conns ?? {}).filter(([, c]) => c.signedIn);
      void Promise.all(
        signedIn.map(([id, { client }]) =>
          client.call("drafts", { query: { q } }).then(
            (d) => (d.searched ? d.drafts.map((x) => `${id}/${x.id}`) : []),
            () => [],
          ),
        ),
      ).then((ids) => live && setFound({ q, ids: new Set(ids.flat()) }));
    }, 150);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [q, sources.conns]);
  return found.q === q ? found.ids : new Set();
}

/**
 * The rows at the top of the library for writing that is no canvas yet and whose name or text has the query: the notes only
 * this phone has, and each source's drafts of new canvases. Tap goes on writing, holding a row opens its menu.
 */
export function DraftRows(props: {
  now: number;
  again?: number;
  query?: string;
  /** Told whether there are rows. */ onShown?: (any: boolean) => void;
}) {
  const { colors } = useTheme();
  const { nav, sources } = useShell();
  const query = (props.query ?? "").trim().toLowerCase();
  const phone = usePhoneNotes();
  // A note the phone's row stands for, or that has become a canvas, needs no row as a draft.
  const drafts = shownDrafts(useNewDrafts(props.again ?? 0), phone.withRow);
  const found = useFoundDrafts(query);
  const notes = useNoteSources([...new Set(drafts.map((d) => d.sourceId))].sort().join(" "));
  const list = sources.list ?? [];
  /** With several sources, two drafts of the same name are told apart by where they are. */
  const place = (id: string) => {
    const s = list.length > 1 ? list.find((x) => x.id === id) : undefined;
    if (!s) return "";
    const at = sourceHint(list, s);
    return ` in ${s.name}${at ? ` (${at})` : ""}`;
  };
  const [held, setHeld] = useOpenOn<Held>((h) => h.place);
  const rows = [
    ...phone.rows.map((r) => ({
      id: `note-${r.key}`,
      title: r.title,
      has: r.text.toLowerCase().includes(query),
      kind: undefined as string | undefined,
      label: `${r.title}, ${r.line}`,
      line: r.line,
      lock: r.place === PHONE,
      screen: { name: "canvas" as const, source: r.place, note: r.key },
      name: r.name,
      of: { kind: "note", key: r.key, closed: r.closed } as Written,
    })),
    ...drafts.map(({ sourceId, id, title, firstLine, updatedAt, unsaved }) => {
      const words = draftRowWords({ title, first_line: firstLine }, notes.has(sourceId), place(sourceId));
      return {
        id: `draft-${id ?? "unsaved"}`,
        ...words,
        has: found.has(`${sourceId}/${id}`),
        label: `${words.label}${unsaved ? ", only on this phone, not saved yet" : ""}`,
        line: unsaved ? "Only on this phone · not saved yet" : `Only you · saved ${shortAgo(updatedAt, props.now)}`,
        lock: true,
        screen: { name: "canvas" as const, source: sourceId, ...(id ? { draft: id } : {}) },
        name: title.trim(),
        of: (id && !unsaved ? { kind: "draft", id, updatedAt } : { kind: "unsaved", id }) as Written,
      };
    }),
  ].filter((row) => row.has || row.title.toLowerCase().includes(query));
  const { onShown } = props;
  const any = rows.length > 0;
  useLayoutEffect(() => {
    onShown?.(any);
    return () => onShown?.(false);
  }, [any, onShown]);
  const open = (row: (typeof rows)[number]) => nav({ type: "push", screen: row.screen });
  const sheets = <DraftSheets held={held} onShow={setHeld} />;
  if (!any) return sheets;
  return (
    <>
      <View style={[styles.group, { borderColor: colors.lineStrong, backgroundColor: colors.sheet }]}>
        {rows.map((row, i) => (
          <Pressable
            key={`${row.screen.source}/${row.id}`}
            testID={row.id}
            accessibilityRole="button"
            accessibilityLabel={row.label}
            onPress={() => open(row)}
            {...onHold(() =>
              setHeld({ place: row.screen.source, title: row.title, name: row.name, of: row.of, open: () => open(row), show: "menu" }),
            )}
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
                {row.title}
              </Text>
              {row.kind ? <Text style={[styles.small, { color: colors.muted }]}>{row.kind}</Text> : null}
              <View style={styles.meta}>
                {row.lock ? <Icon name="lock" size={14} color={colors.muted} /> : null}
                <Text style={[styles.small, { color: colors.muted }]}>{row.line}</Text>
              </View>
            </View>
          </Pressable>
        ))}
      </View>
      {sheets}
    </>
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
