import { useCallback, useMemo, useRef, useState } from "react";
import { FlatList, RefreshControl, StyleSheet, View } from "react-native";
import { LiveText } from "../../ui/spoken";
import { Text } from "../../ui/Text";
import { isFiltering, linkOpened, rowNewLabel, type LibraryFilter, type LibraryRow, type RecentEntry } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { LibraryItem, SharedItem } from "@cadenza/app-transport/api";
import { useLibrary, useRecent, useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Sheet } from "../../ui/Sheet";
import { AgentPublishNotices } from "./AgentPublishNotice";
import { BoxRow, type BoxActions } from "./BoxRow";
import { EmptyState } from "./EmptyState";
import { FilterLine } from "./FilterLine";
import { FilterSheet } from "./FilterSheet";
import { GroupSheet } from "./GroupSheet";
import { ItemRow, type RowPlace } from "./ItemRow";
import { emptyMessage, listedRows, nothingNeedsYou, signedOutOfAll } from "./libraryEmpty";
import { LibraryHeader } from "./LibraryHeader";
import { NoSources } from "./NoSources";
import { PullStatus } from "./PullStatus";
import { RecentSection } from "./RecentSection";
import { RowMenuSheet } from "./RowMenuSheet";
import { SearchBox } from "./SearchBox";
import { ShareRequestCard } from "./ShareRequestCard";
import { ShareRequestsHead } from "./ShareRequestsHead";
import { ShareRequestRow } from "./ShareRequestRow";
import { SignedOut } from "./SignedOut";
import { useAlwaysShown } from "./useAlwaysShown";
import { useArchived } from "./useArchived";
import { useBringIntoView } from "./useBringIntoView";
import { useFolded } from "./useFolded";
import { useGroupByPref } from "./useGroupByPref";
import { useLibraryView } from "./useLibraryView";
import { useRowMenu, type RowMenuLinks } from "./useRowMenu";
import { useShareRequests } from "./useShareRequests";
import { ManageSheets, type Managed } from "./ManageSheets";
import { DraftRows } from "./DraftRows";
import { NewPill } from "./NewPill";
import { useScrollKeep, type ScrollKeep } from "./useScrollKeep";
import { LiveText } from "../../ui/spoken";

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
  menu: RowMenuLinks;
}

/** The library: every source merged, with filters, share requests, pull to refresh and a row menu on long-press. */
/** What a group's head and foot do: fold, show more or fewer, sign in. */
function useBoxActions(fold: BoxActions["fold"], { onSignIn, selected }: Pick<LibraryScreenProps, "onSignIn" | "selected">): BoxActions {
  const { library } = useShell().sources;
  return useMemo<BoxActions>(
    () => ({
      signIn: onSignIn,
      fold,
      toggle: (source, box) => library.toggleBox(source, box),
      more: (source, box) => void library.showMore(source, box),
      fewer: (source, box) => library.showFewer(source, box, selected?.source === source ? selected.id : undefined),
    }),
    [library, fold, onSignIn, selected],
  );
}

export function LibraryScreen(props: LibraryScreenProps) {
  const { colors } = useTheme();
  const { sources, toast, recent } = useShell();
  const state = useLibrary();
  const opened = useRecent();
  const [groupBy, setGroupBy] = useGroupByPref(sources.library);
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
  const { selected } = props;
  const { folded, toggle } = useFolded();
  const { always, fold, showNew, forget } = useAlwaysShown(state, selected, toggle);
  const view = useLibraryView(state, { groupBy, folded, always }, setFilter);
  const [pulls, setPulls] = useState(0);
  const shares = useShareRequests();
  const { restore, list: seen } = useArchived();
  const { senders } = shares;
  const list = useRef<FlatList<LibraryRow>>(null);
  const kept = useScrollKeep(list, props.scroll);
  const signedOut = signedOutOfAll(state.allLibs, sources.list?.length ?? 0);
  const hidden = signedOut.length > 0;
  const rows = useMemo(() => (hidden ? [] : listedRows(view.rows, state.filter)), [hidden, view.rows, state.filter]);
  const into = useBringIntoView(list, rows);
  const boxes = useBoxActions(fold, props);
  const [managed, setManaged] = useState<Managed | null>(null);
  const [shareOpen, setShareOpen] = useState<{ sourceId: string; item: SharedItem; sourceName: string } | null>(null);

  const renderRow = useCallback(
    ({ item: r, index }: { item: LibraryRow; index: number }) => {
      if (r.kind !== "item") return <BoxRow row={r} rows={rows} index={index} actions={boxes} foldable={!isFiltering(state.filter)} />;
      const name = r.showSource ? state.libs.find((l) => l.source.id === r.sourceId)?.source.name : undefined;
      const sel = selected?.source === r.sourceId && selected.id === r.item.id;
      return (
        <ItemRow
          item={r.item}
          sourceName={name}
          selected={sel}
          place={placeOf(rows, index)}
          now={view.now}
          thumbs={sources.conns[r.sourceId]?.thumbs}
          newLabel={rowNewLabel(r.item, opened.entries, r.sourceId)}
          done={r.done}
          from={r.item.author === "shared" ? senders[`${r.sourceId}/${r.item.id}`] : undefined}
          onOpen={(it) => {
            if (it.author === "shared" && it.shared_url) {
              const link = linkOpened(it.shared_url, it.title);
              if (link) recent?.opened(link);
              props.onOpenLink(it.shared_url);
            } else props.onOpen(r.sourceId, it.id);
          }}
          onMenu={(it) => setMenuItem({ source: r.sourceId, item: it })}
          onRestore={(it) => restore(r.sourceId, it.id)}
        />
      );
    },
    [props, selected, state.libs, view.now, rows, boxes, state.filter, opened.entries, recent, sources.conns, senders, restore],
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
  const requests = view.query.trim() || showingRecent || signedOut.length ? [] : shares.requests;

  const empty = emptyMessage(state.libs, state.filter, view.names);
  // No source has given its saved library or the server's yet.
  const starting = state.loading && !!sources.list?.length && state.allLibs.length === 0;
  // Until a source you are signed in to has loaded, a count of 0 would be wrong.
  const total = sources.list?.length && !state.allLibs.some((l) => l.signedIn) ? undefined : view.totals.total;
  const offline = state.libs.filter((l) => l.signedIn && !l.reachable);
  const actions = useRowMenu(menuItem?.source ?? "", props.menu, setManaged);
  const loadMore = () => state.libs.forEach((l) => void sources.library.loadMore(l.source.id));
  // You took over: the list stays where you put it.
  const touched = () => {
    kept.stop();
    into.stop();
  };
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <FlatList
        ref={list}
        {...seen}
        testID="library"
        onScroll={(e) => {
          kept.onScroll(e.nativeEvent.contentOffset.y);
        }}
        onScrollBeginDrag={touched}
        onTouchStart={touched}
        onLayout={(e) => kept.onLayout(e.nativeEvent.layout.height)}
        onContentSizeChange={(_, h) => {
          kept.onContentSize(h);
          into.onDrawn();
        }}
        onScrollToIndexFailed={into.onFailed}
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
            {props.sidebar || showingRecent || isFiltering({ ...state.filter, q: "" }) ? null : (
              <DraftRows now={view.now} again={pulls} query={view.query} />
            )}
            {view.query.trim() || showingRecent ? null : <AgentPublishNotices />}
            {requests.length ? <ShareRequestsHead /> : null}
            {!view.query.trim() && shares.error && !offline.length ? (
              <Text style={[styles.note, { color: colors.danger }]}>{shares.error}</Text>
            ) : null}
            {rows.length && !showingRecent && nothingNeedsYou(state.libs, state.filter) ? (
              <LiveText testID="nothing-needs-you" style={[styles.note, { color: colors.text }]}>
                {S.library.nothingNeedsYou}
              </LiveText>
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
              forget();
              void sources.library.refresh();
              shares.reload();
              setPulls((n) => n + 1);
            }}
            colors={[colors.accent]}
            tintColor={colors.accent}
          />
        }
        onEndReached={loadMore}
        onEndReachedThreshold={0.5}
        ListFooterComponent={
          <View style={styles.foot}>
            {/* Folded rows add no height, so the end may never be reached by scrolling. */}
            {!showingRecent && state.libs.some((l) => l.reachable && l.view?.next) ? (
              <LinkButton testID="load-more" label={S.library.loadMore} onPress={loadMore} />
            ) : null}
          </View>
        }
      />
      <NewPill
        count={showingRecent ? 0 : view.waiting}
        onPress={() => {
          const row = showNew();
          if (row) into.bring(row);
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
  foot: { minHeight: 48, alignItems: "center" },
});
