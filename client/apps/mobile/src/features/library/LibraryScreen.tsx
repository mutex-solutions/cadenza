import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { FlatList, LayoutAnimation, RefreshControl, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import type { LibraryFilter, LibraryRow } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { LibraryItem, SharedItem } from "@cadenza/app-transport/api";
import { useLibrary, useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Sheet } from "../../ui/Sheet";
import { EmptyState } from "./EmptyState";
import { FilterLine } from "./FilterLine";
import { FilterSheet } from "./FilterSheet";
import { GroupSheet } from "./GroupSheet";
import { ItemRow, type RowPlace } from "./ItemRow";
import { emptyMessage } from "./libraryEmpty";
import { LibraryHeader } from "./LibraryHeader";
import { NoSources } from "./NoSources";
import { PullStatus } from "./PullStatus";
import { RowHeading } from "./RowHeading";
import { RowMenuSheet, type RowMenuActions } from "./RowMenuSheet";
import { SearchBox } from "./SearchBox";
import { ShareRequestCard } from "./ShareRequestCard";
import { ShareRequestRow } from "./ShareRequestRow";
import { useGroupByPref } from "./useGroupByPref";
import { useLibraryView } from "./useLibraryView";
import { useShareRequests } from "./useShareRequests";
import { ManageSheets, type Managed } from "./ManageSheets";
import { DraftRows } from "./DraftRows";
import { NewPill, useNewItems } from "./NewPill";

/** What the library asks of the screen around it. */
export interface LibraryScreenProps {
  /** The artifact open beside the sidebar, highlighted. */
  selected?: { source: string; id: string } | null;
  /** The sidebar on a Fold or tablet: compact, no title block. */
  sidebar?: boolean;
  onOpen: (source: string, id: string) => void;
  onOpenLink: (text: string) => void;
  onSignIn: (sourceId: string) => void;
  /** Copy link and Who can read from a row's menu. */
  menu: {
    copyLink: (source: string, id: string) => void;
    access: (source: string, id: string) => void;
    share?: (source: string, id: string, title: string) => void;
  };
}

/**
 * The library (plan §5.1): every source merged, the filter line, share
 * requests waiting for an answer, pull to refresh, long-press for a row's menu.
 */
export function LibraryScreen(props: LibraryScreenProps) {
  const { colors } = useTheme();
  const { sources, toast } = useShell();
  const state = useLibrary();
  const [groupBy, setGroupBy] = useGroupByPref();
  const [sheet, setSheet] = useState<"filter" | "group" | null>(null);
  const [menuItem, setMenuItem] = useState<{ source: string; item: LibraryItem } | null>(null);
  const setFilter = useCallback((f: LibraryFilter) => void sources.library.setFilter(f), [sources.library]);
  const view = useLibraryView(state, groupBy, setFilter);
  const shares = useShareRequests();
  const list = useRef<FlatList<LibraryRow>>(null);
  const [offset, setOffset] = useState(0);
  const ids = useMemo(() => view.rows.flatMap((r) => (r.kind === "item" ? [r.item.id] : [])), [view.rows]);
  const fresh = useNewItems(ids, offset);
  useEaseIn(ids);
  const [managed, setManaged] = useState<Managed | null>(null);
  const [shareOpen, setShareOpen] = useState<{ sourceId: string; item: SharedItem; sourceName: string } | null>(null);

  const renderRow = useCallback(
    ({ item: r, index }: { item: LibraryRow; index: number }) => {
      if (r.kind !== "item") return <RowHeading row={r} onSignIn={props.onSignIn} />;
      const name = r.showSource ? state.libs.find((l) => l.source.id === r.sourceId)?.source.name : undefined;
      const sel = props.selected?.source === r.sourceId && props.selected.id === r.item.id;
      return (
        <ItemRow
          item={r.item}
          showAgent={r.showAgent}
          sourceName={name}
          selected={sel}
          place={placeOf(view.rows, index)}
          now={view.now}
          onOpen={(it) => (it.author === "shared" && it.shared_url ? props.onOpenLink(it.shared_url) : props.onOpen(r.sourceId, it.id))}
          onMenu={(it) => setMenuItem({ source: r.sourceId, item: it })}
        />
      );
    },
    [props, state.libs, view.now, view.rows],
  );

  const empty = emptyMessage(state.libs, state.filter, view.names);
  const offline = state.libs.filter((l) => l.signedIn && !l.reachable);
  const src = menuItem?.source ?? "";
  const actions: RowMenuActions = {
    copyLink: (it) => props.menu.copyLink(src, it.id),
    access: (it) => props.menu.access(src, it.id),
    share: props.menu.share ? (it) => props.menu.share?.(src, it.id, it.title) : undefined,
    rename: (it) => setManaged({ source: src, item: it, action: "rename" }),
    remove: (it) => setManaged({ source: src, item: it, action: "delete" }),
    star: (it, on) => {
      if (it.author !== "shared" && !it.shared_url) void sources.library.star(src, it.id, on);
    },
    toast: (t) => toast(t),
  };
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <FlatList
        ref={list}
        testID="library"
        onScroll={(e) => setOffset(e.nativeEvent.contentOffset.y)}
        scrollEventThrottle={200}
        keyboardShouldPersistTaps="handled"
        data={view.rows}
        keyExtractor={(r) => r.key}
        renderItem={renderRow}
        ListHeaderComponent={
          <>
            <PullStatus refreshing={state.refreshing} />
            <LibraryHeader compact={props.sidebar} total={view.totals.total} needsYou={view.totals.needsYou} />
            <SearchBox
              value={view.query}
              onChange={view.setQuery}
              groupBy={groupBy}
              onGroup={() => setSheet("group")}
              onOpenLink={props.onOpenLink}
            />
            <FilterLine
              filter={state.filter}
              needsYou={view.totals.needsYou}
              starred={view.totals.starred}
              shown={view.totals.shown}
              total={view.totals.total}
              names={view.names}
              onChange={setFilter}
              onOpenFilter={() => setSheet("filter")}
            />
            {/* An unreachable source says so once: in the empty state, or the quiet line below (UP-16). */}
            {state.error && !offline.length && empty.tone !== "offline" ? (
              <Text style={[styles.note, { color: colors.danger }]}>{state.error}</Text>
            ) : null}
            {/* Offline with saved rows still shown: one quiet line (an empty library says it instead). */}
            {offline.length && view.rows.length ? (
              <Text testID="offline-line" style={[styles.note, { color: colors.muted }]}>
                Can&apos;t reach {offline.length === 1 && offline[0] ? offline[0].source.name : "some sources"}. Showing what was saved.
              </Text>
            ) : null}
            {props.sidebar ? null : <DraftRows now={view.now} />}
            {shares.requests.length ? (
              <View style={styles.shareHead} accessible accessibilityRole="header" accessibilityLabel={S.sharing.requests}>
                <Icon name="users" size={16} color={colors.accent} />
                <Text style={[styles.shareTitle, { color: colors.text }]}>{S.sharing.requests}</Text>
              </View>
            ) : null}
            {shares.error ? <Text style={[styles.note, { color: colors.danger }]}>{shares.error}</Text> : null}
            {shares.requests.map((r, i) => (
              <ShareRequestRow
                key={`${r.sourceId}/${r.item.id}`}
                item={r.item}
                sourceName={state.libs.length > 1 ? r.sourceName : undefined}
                first={i === 0}
                last={i === shares.requests.length - 1}
                onOpen={() => setShareOpen(r)}
              />
            ))}
          </>
        }
        ListEmptyComponent={
          state.loading ? undefined : (sources.list?.length ?? 0) === 0 ? (
            <NoSources />
          ) : (
            <EmptyState testID="library-empty" title={empty.title} body={empty.body} tone={empty.tone} />
          )
        }
        refreshControl={
          <RefreshControl
            refreshing={state.refreshing}
            onRefresh={() => {
              void sources.library.refresh();
              shares.reload();
            }}
            colors={[colors.accent]}
            tintColor={colors.accent}
          />
        }
        onEndReached={() => state.libs.forEach((l) => void sources.library.loadMore(l.source.id))}
        onEndReachedThreshold={0.5}
        ListFooterComponent={<View style={styles.foot} />}
      />
      <NewPill
        count={fresh.count}
        onPress={() => {
          fresh.clear();
          list.current?.scrollToOffset({ offset: 0, animated: true });
        }}
      />
      <FilterSheet
        visible={sheet === "filter"}
        filter={state.filter}
        libs={state.libs}
        onChange={setFilter}
        onClose={() => setSheet(null)}
      />
      <GroupSheet visible={sheet === "group"} value={groupBy} onPick={setGroupBy} onClose={() => setSheet(null)} />
      <RowMenuSheet item={menuItem?.item ?? null} actions={actions} onClose={() => setMenuItem(null)} />
      <ManageSheets target={managed} onClose={() => setManaged(null)} />
      <Sheet visible={shareOpen !== null} title={S.sharing.request} onClose={() => setShareOpen(null)} testID="share-request-sheet">
        {shareOpen ? (
          <ShareRequestCard
            item={shareOpen.item}
            sourceName={state.libs.length > 1 ? shareOpen.sourceName : undefined}
            actions={shares.actions(shareOpen.sourceId)}
            onDone={() => setShareOpen(null)}
          />
        ) : null}
      </Sheet>
    </View>
  );
}

/** Where an item row sits among its neighbours: a group runs while rows are items. */
function placeOf(rows: readonly LibraryRow[], i: number): RowPlace {
  return { first: rows[i - 1]?.kind !== "item", last: rows[i + 1]?.kind !== "item" };
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  note: { fontFamily: MONO, fontSize: 13, paddingHorizontal: 16, paddingTop: 12 },
  foot: { height: 48 },
  shareHead: { flexDirection: "row", alignItems: "center", gap: 8, paddingTop: 22, paddingBottom: 10, paddingHorizontal: 16 },
  shareTitle: { fontFamily: MONO, fontSize: 16, lineHeight: 22, fontWeight: "500" },
});

/**
 * New rows ease in where they belong instead of the list jumping (the mock's
 * `.row.enter`): the next layout change animates when rows arrive.
 * @internal Exported for its tests.
 */
export function useEaseIn(ids: readonly string[]): void {
  const seen = useRef<number | null>(null);
  useEffect(() => {
    if (seen.current !== null && ids.length > seen.current) LayoutAnimation.configureNext(LayoutAnimation.Presets.easeInEaseOut);
    seen.current = ids.length;
  }, [ids]);
}
