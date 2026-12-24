import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { FlatList, LayoutAnimation, RefreshControl, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { linkOpened, rowNewLabel, type LibraryFilter, type LibraryRow, type RecentEntry } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { LibraryItem, SharedItem } from "@cadenza/app-transport/api";
import { useLibrary, useRecent, useShell } from "../../app/shell";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import { Sheet } from "../../ui/Sheet";
import { EmptyState } from "./EmptyState";
import { FilterLine } from "./FilterLine";
import { FilterSheet } from "./FilterSheet";
import { GroupSheet } from "./GroupSheet";
import { ItemRow, type RowPlace } from "./ItemRow";
import { emptyMessage, listedRows, signedOutOfAll } from "./libraryEmpty";
import { LibraryHeader } from "./LibraryHeader";
import { NoSources } from "./NoSources";
import { PullStatus } from "./PullStatus";
import { RecentSection } from "./RecentSection";
import { RowHeading } from "./RowHeading";
import { RowMenuSheet, type RowMenuActions } from "./RowMenuSheet";
import { SearchBox } from "./SearchBox";
import { ShareRequestCard } from "./ShareRequestCard";
import { ShareRequestRow } from "./ShareRequestRow";
import { SignedOut } from "./SignedOut";
import { useGroupByPref } from "./useGroupByPref";
import { useLibraryView } from "./useLibraryView";
import { useShareRequests } from "./useShareRequests";
import { ManageSheets, type Managed } from "./ManageSheets";
import { DraftRows } from "./DraftRows";
import { NewPill, useNewItems } from "./NewPill";
import { useScrollKeep, type ScrollKeep } from "./useScrollKeep";

/** What the library asks of the screen around it. */
export interface LibraryScreenProps {
  /** The artifact open beside the sidebar, highlighted. */
  selected?: { source: string; id: string } | null;
  /** The sidebar on a Fold or tablet: compact, no title block. */
  sidebar?: boolean;
  /** Where the list was scrolled, kept while an artifact is open so Back returns there. */
  scroll?: ScrollKeep;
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

/** The library: every source merged, with filters, share requests, pull to refresh and a row menu on long-press. */
export function LibraryScreen(props: LibraryScreenProps) {
  const { colors } = useTheme();
  const { sources, toast, recent } = useShell();
  const state = useLibrary();
  const opened = useRecent();
  const [groupBy, setGroupBy] = useGroupByPref();
  const [sheet, setSheet] = useState<"filter" | "group" | null>(null);
  const [menuItem, setMenuItem] = useState<{ source: string; item: LibraryItem } | null>(null);
  const setFilter = useCallback((f: LibraryFilter) => void sources.library.setFilter(f), [sources.library]);
  // Any other chip, a removed tag or Clear goes back to the library from Recently viewed.
  const changeFilter = useCallback(
    (f: LibraryFilter) => {
      recent?.show(false);
      setFilter(f);
    },
    [recent, setFilter],
  );
  const view = useLibraryView(state, groupBy, setFilter);
  const shares = useShareRequests();
  const { senders } = shares;
  const list = useRef<FlatList<LibraryRow>>(null);
  const [offset, setOffset] = useState(0);
  const kept = useScrollKeep(list, props.scroll);
  const ids = useMemo(() => view.rows.flatMap((r) => (r.kind === "item" ? [r.item.id] : [])), [view.rows]);
  const items = useMemo(() => state.libs.flatMap((l) => (l.signedIn ? l.items : [])), [state.libs]);
  const fresh = useNewItems(items, offset, state.loading);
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
          sourceName={name}
          selected={sel}
          place={placeOf(view.rows, index)}
          now={view.now}
          thumbs={sources.conns[r.sourceId]?.thumbs}
          newLabel={rowNewLabel(r.item, opened.entries, r.sourceId)}
          from={r.item.author === "shared" ? senders[`${r.sourceId}/${r.item.id}`] : undefined}
          onOpen={(it) => {
            if (it.author === "shared" && it.shared_url) {
              const link = linkOpened(it.shared_url, it.title);
              if (link) recent?.opened(link);
              props.onOpenLink(it.shared_url);
            } else props.onOpen(r.sourceId, it.id);
          }}
          onMenu={(it) => setMenuItem({ source: r.sourceId, item: it })}
        />
      );
    },
    [props, state.libs, view.now, view.rows, opened.entries, recent, sources.conns, senders],
  );
  const openRecent = (e: RecentEntry) => {
    if (e.kind === "artifact" && e.source !== undefined && e.id) props.onOpen(e.source, e.id);
    else props.onOpenLink(e.url);
  };
  const undoable = (text: string, change: () => void) => {
    if (!recent) return;
    const before = recent.getState().entries;
    change();
    toast(text, () => recent.restore(before));
  };
  const showingRecent = opened.showing;
  const signedOut = signedOutOfAll(state.allLibs, sources.list?.length ?? 0);
  const requests = view.query.trim() || showingRecent || signedOut.length ? [] : shares.requests;

  const empty = emptyMessage(state.libs, state.filter, view.names);
  const rows = signedOut.length ? [] : listedRows(view.rows, state.filter);
  // No source has given its saved library or the server's yet.
  const starting = state.loading && !!sources.list?.length && state.allLibs.length === 0;
  // Until a source you are signed in to has loaded, a count of 0 would be wrong.
  const total = sources.list?.length && !state.allLibs.some((l) => l.signedIn) ? undefined : view.totals.total;
  const offline = state.libs.filter((l) => l.signedIn && !l.reachable);
  const src = menuItem?.source ?? "";
  const setPublished = (source: string, id: string, on: boolean) => {
    const client = sources.conns[source]?.client;
    if (!client) return;
    client.call(on ? "artifact-publish" : "artifact-unpublish", { params: { id } }).then(
      () => {
        void sources.library.reload(source);
        toast(on ? "Published again" : "Unpublished", () => setPublished(source, id, !on));
      },
      (e: unknown) => toast(errorText(e)),
    );
  };
  const actions: RowMenuActions = {
    copyLink: (it) => props.menu.copyLink(src, it.id),
    access: (it) => props.menu.access(src, it.id),
    share: props.menu.share ? (it) => props.menu.share?.(src, it.id, it.title) : undefined,
    rename: (it) => setManaged({ source: src, item: it, action: "rename" }),
    remove: (it) => setManaged({ source: src, item: it, action: "delete" }),
    report: (it) => setManaged({ source: src, item: it, action: "report" }),
    publish: (it, on) => setPublished(src, it.id, on),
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
        onScroll={(e) => {
          setOffset(e.nativeEvent.contentOffset.y);
          kept.onScroll(e.nativeEvent.contentOffset.y);
        }}
        onScrollBeginDrag={kept.stop}
        onTouchStart={kept.stop}
        onLayout={(e) => kept.onLayout(e.nativeEvent.layout.height)}
        onContentSizeChange={(_, h) => kept.onContentSize(h)}
        initialNumToRender={kept.firstRows}
        scrollEventThrottle={200}
        keyboardShouldPersistTaps="handled"
        data={showingRecent ? [] : rows}
        keyExtractor={(r) => r.key}
        renderItem={renderRow}
        ListHeaderComponent={
          <>
            <PullStatus refreshing={state.refreshing} />
            <LibraryHeader compact={props.sidebar} total={total} needsYou={view.totals.needsYou} />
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
              total={total}
              names={view.names}
              onChange={changeFilter}
              onOpenFilter={() => setSheet("filter")}
              recent={
                recent ? { count: opened.entries.length, showing: showingRecent, onToggle: () => recent.show(!showingRecent) } : undefined
              }
            />
            {showingRecent ? (
              <RecentSection
                entries={opened.entries}
                libs={state.libs}
                query={view.query}
                now={view.now}
                onOpen={openRecent}
                onRemove={(e) => undoable(S.library.recentRemoved, () => recent?.remove(e.url))}
                onClear={() => undoable(S.library.recentCleared, () => recent?.clear())}
              />
            ) : null}
            {/* An unreachable source says so once: in the empty state, or the quiet line below. */}
            {state.error && !offline.length && empty.tone !== "offline" ? (
              <Text style={[styles.note, { color: colors.danger }]}>{state.error}</Text>
            ) : null}
            {offline.length && rows.length ? (
              <Text testID="offline-line" style={[styles.note, { color: colors.muted }]}>
                Can&apos;t reach {offline.length === 1 && offline[0] ? offline[0].source.name : "some sources"}. Showing what was saved.
              </Text>
            ) : null}
            {props.sidebar || showingRecent ? null : <DraftRows now={view.now} />}
            {requests.length ? (
              <View style={styles.shareHead} accessible accessibilityRole="header" accessibilityLabel={S.sharing.requests}>
                <Icon name="users" size={16} color={colors.accent} />
                <Text style={[styles.shareTitle, { color: colors.text }]}>{S.sharing.requests}</Text>
              </View>
            ) : null}
            {!view.query.trim() && shares.error && !offline.length ? (
              <Text style={[styles.note, { color: colors.danger }]}>{shares.error}</Text>
            ) : null}
            {requests.map((r, i) => (
              <ShareRequestRow
                key={`${r.sourceId}/${r.item.id}`}
                item={r.item}
                sourceName={state.libs.length > 1 ? r.sourceName : undefined}
                first={i === 0}
                last={i === requests.length - 1}
                onOpen={() => setShareOpen(r)}
              />
            ))}
          </>
        }
        ListEmptyComponent={
          showingRecent ? undefined : starting ? (
            <EmptyState testID="library-loading" title={S.library.loading} />
          ) : signedOut.length ? (
            <SignedOut sources={signedOut} onSignIn={props.onSignIn} />
          ) : state.loading ? undefined : (sources.list?.length ?? 0) === 0 ? (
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
        libs={state.allLibs}
        onChange={changeFilter}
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
 * New rows ease in instead of the list jumping: the next layout change animates when rows arrive.
 * @internal Exported for its tests.
 */
export function useEaseIn(ids: readonly string[]): void {
  const seen = useRef<number | null>(null);
  useEffect(() => {
    if (seen.current !== null && ids.length > seen.current) LayoutAnimation.configureNext(LayoutAnimation.Presets.easeInEaseOut);
    seen.current = ids.length;
  }, [ids]);
}
