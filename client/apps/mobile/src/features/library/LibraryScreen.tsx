import { useCallback, useMemo, useRef, useState, type RefObject } from "react";
import { FlatList, RefreshControl, StyleSheet, View } from "react-native";
import { ErrorLine, LiveText } from "../../ui/spoken";
import { sourceWords, isFiltering, isOriginal, type LibraryFilter, type LibraryRow, type RecentEntry } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { useLibrary, useRecent, useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Sheet } from "../../ui/Sheet";
import { MovedNotice } from "../sources/MovedNotice";
import { AgentPublishNotices } from "./AgentPublishNotice";
import type { BoxActions } from "./BoxRow";
import { EmptyState } from "./EmptyState";
import { FilterLine } from "./FilterLine";
import { FilterSheet } from "./FilterSheet";
import { GroupSheet } from "./GroupSheet";
import { emptyMessage, listedPages, listedRows, nothingNeedsYou, signedOutOfAll } from "./libraryEmpty";
import { loadAtEnd } from "./loadAtEnd";
import { LibraryHeader } from "./LibraryHeader";
import { NotifyCard } from "./NotifyCard";
import { NoSources } from "./NoSources";
import { OfflineLine } from "./OfflineLine";
import { PullStatus } from "./PullStatus";
import { cantReach, failureSaid, pullResult } from "./pullResult";
import { RecentSection } from "./RecentSection";
import { RowMenuSheet } from "./RowMenuSheet";
import { SearchBox } from "./SearchBox";
import { ShareRequestCard } from "./ShareRequestCard";
import { KeysInLibrary } from "../keys/KeysInLibrary";
import { ShareRequestsHead } from "./ShareRequestsHead";
import { ShareRequestRow } from "./ShareRequestRow";
import { SharedPages } from "./SharedPages";
import { SignedOut } from "./SignedOut";
import { StillReading } from "./StillReading";
import { UsageReminder } from "./UsageReminder";
import { useAlwaysShown } from "./useAlwaysShown";
import { useArchived } from "./useArchived";
import { useFolded } from "./useFolded";
import { useGroupByPref } from "./useGroupByPref";
import { useLibraryView } from "./useLibraryView";
import { useListPlace } from "./useListPlace";
import { useLostSources } from "./useLostSources";
import { useOpenOn } from "./useOpenOn";
import { NEAR_END } from "./useLoadOn";
import { useRowMenu, type RowMenuLinks } from "./useRowMenu";
import { useRowRenderer } from "./useRowRenderer";
import { useShareRequests, type ReceivedShare } from "./useShareRequests";
import { ManageSheets, type Managed } from "./ManageSheets";
import { DraftRows, type ShownDrafts } from "./DraftRows";
import { NewPill } from "./NewPill";
import type { ScrollKeep } from "./useScrollKeep";

/** Between the last row and the line that says a source is away. */
const CLEAR = 16;

/** What the library asks of the screen around it. */
export interface LibraryScreenProps {
  /** The artifact open beside the sidebar, highlighted. */
  selected?: { source: string; id: string } | null;
  /** The sidebar on a Fold or tablet: compact, no title block. */
  sidebar?: boolean;
  /** Where the list was scrolled, kept while an artifact is open so Back returns there. */
  scroll?: ScrollKeep;
  /** post: the version a search found its words in. */
  onOpen: (source: string, id: string, post?: string) => void;
  onOpenLink: (text: string) => void;
  onSignIn: (sourceId: string) => void;
  /** Copy link and Who can read from a row's menu. */
  menu: RowMenuLinks;
}

/** What the list says of servers that are away or moved, and the room its line takes at the list's end. */
function useAway(libs: ReturnType<typeof useLibrary>["libs"], tone: ReturnType<typeof emptyMessage>["tone"], rows: number) {
  const moved = useShell().sources.movedTo ?? {};
  const here = libs.filter((l) => !moved[l.source.id]);
  const offline = cantReach(here);
  // Only the line knows of a server that went away since: what stands above and between the rows would move them.
  const away = cantReach(here, useLostSources());
  // Kept once it is gone: a list scrolled to its end would move.
  const [room, setRoom] = useState(0);
  return {
    moved,
    offline,
    // The notice above the list says why nothing is there.
    onlyMoved: tone === "offline" && !offline,
    offlineLine: rows > 0 || tone !== "offline" ? away : undefined,
    room,
    setRoom,
  };
}

/** How many there are in all; undefined until a source you are signed in to has loaded: 0 would be wrong. */
function countOf(hasSources: boolean, libs: ReturnType<typeof useLibrary>["allLibs"], total: number, pages: number): number | undefined {
  return hasSources && !libs.some((l) => l.signedIn) ? undefined : total + pages;
}

/** What a group's head and foot do: fold, show more, fewer or all, sign in. */
function useBoxActions(
  list: RefObject<FlatList<LibraryRow> | null>,
  fold: BoxActions["fold"],
  { onSignIn, selected }: Pick<LibraryScreenProps, "onSignIn" | "selected">,
): BoxActions {
  const { library } = useShell().sources;
  return useMemo<BoxActions>(
    () => ({
      signIn: onSignIn,
      fold,
      toggle: (source, box) => library.toggleBox(source, box),
      more: (source, box) => void library.showMore(source, box),
      fewer: (source, box) => library.showFewer(source, box, selected?.source === source ? selected.id : undefined),
      all: () => {
        void library.setFilter({ ...library.getState().filter, need: true });
        // The rows start anew under the filter.
        list.current?.scrollToOffset({ offset: 0, animated: false });
      },
    }),
    [library, list, fold, onSignIn, selected],
  );
}

/** The library: every source merged, with filters, share requests, pull to refresh and a row menu on long-press. */
export function LibraryScreen(props: LibraryScreenProps) {
  const { colors } = useTheme();
  const { sources, toast, recent, notify } = useShell();
  const state = useLibrary();
  const opened = useRecent();
  const [groupBy, setGroupBy] = useGroupByPref(sources.library);
  const [sheet, setSheet] = useState<"filter" | "group" | null>(null);
  const [menuItem, setMenuItem] = useOpenOn<{ source: string; item: LibraryItem }>((m) => m.source);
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
  const [covered, setCovered] = useState(0);
  const [draftsShown, setDraftsShown] = useState<ShownDrafts>(null);
  const shares = useShareRequests();
  const { restore, list: seen } = useArchived();
  const list = useRef<FlatList<LibraryRow>>(null);
  const signedOut = signedOutOfAll(state.allLibs, sources.list?.length ?? 0);
  const hidden = signedOut.length > 0;
  const rows = useMemo(() => (hidden ? [] : listedRows(view.rows, state.filter)), [hidden, view.rows, state.filter]);
  const loadNext = (id: string) => void sources.library.loadMore(id);
  const { back, bring, events, stoppedAt, onHead } = useListPlace(list, {
    rows,
    libs: state.libs,
    keep: props.scroll,
    shown: !opened.showing,
    loadMore: loadNext,
  });
  const boxes = useBoxActions(list, fold, props);
  const [managed, setManaged] = useOpenOn<Managed>((m) => m.source);
  const [shareOpen, setShareOpen] = useOpenOn<ReceivedShare>((r) => r.sourceId);

  const renderRow = useRowRenderer(
    { rows, now: view.now, libs: state.libs, foldable: !isFiltering(state.filter) },
    {
      selected,
      opened: opened.entries,
      senders: shares.senders,
      boxes,
      back,
      onOpen: props.onOpen,
      onOpenLink: props.onOpenLink,
      onMenu: setMenuItem,
      onRestore: restore,
    },
  );
  const openRecent = (e: RecentEntry) => {
    back.opened(e.url);
    if (e.kind === "artifact" && e.source !== undefined && e.id) props.onOpen(e.source, e.id);
    else props.onOpenLink(e.url);
  };
  const undoable = (text: string, change: () => void) => {
    if (!recent) return;
    const before = recent.getState().entries;
    change();
    toast(text, () => recent.restore(before));
  };
  const archived = state.filter.also.includes("archived");
  const requests = view.query.trim() || opened.showing || archived || signedOut.length ? [] : shares.requests;
  // The library's own counts are of artifacts and copies: a list that shows pages counts them too.
  const pages = opened.showing || signedOut.length ? [] : listedPages(shares.pages, state.filter);

  const empty = emptyMessage(state.libs, state.filter, view.names);
  // No source has given its saved library or the server's yet.
  const starting = state.loading && !!sources.list?.length && state.allLibs.length === 0;
  const count = countOf(!!sources.list?.length, state.allLibs, view.totals.total, pages.length);
  const all = count === 0 && draftsShown === "phone" ? undefined : count;
  const yours = state.filter.who === "yours";
  const hideDrafts = isFiltering({ ...state.filter, q: "", who: yours ? "all" : state.filter.who });
  const { moved, offline, onlyMoved, offlineLine, room, setRoom } = useAway(state.libs, empty.tone, rows.length);
  const errorHidden = !!offline || empty.tone === "offline";
  const noRowsSay = rows.length || opened.showing || state.loading || onlyMoved || empty.tone !== "offline" ? undefined : empty.title;
  const failure = failureSaid(errorHidden ? null : state.error, offlineLine, noRowsSay);
  const actions = useRowMenu(
    menuItem?.source ?? "",
    props.menu,
    setManaged,
    menuItem?.item.author === "shared" && !isOriginal(menuItem.item),
  );
  const showNotify = !props.sidebar && !covered && !view.query.trim() && !opened.showing;
  const showMoved = sources.list?.some((s) => moved[s.id]);
  // Headings and the filter line have their own spacing. Separate a flat row from the cards above it just once.
  const separate =
    !opened.showing &&
    rows[0]?.kind === "item" &&
    ((showNotify && notify?.card) || showMoved || draftsShown || requests.length || pages.length);
  const loadMore = () => state.libs.forEach((l) => loadNext(l.source.id));
  return (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <FlatList
        ref={list}
        {...seen}
        testID="library"
        {...events}
        keyboardShouldPersistTaps="handled"
        data={opened.showing ? [] : rows}
        keyExtractor={(r) => r.key}
        renderItem={renderRow}
        ListHeaderComponent={
          <View testID="library-head" onLayout={onHead} style={separate ? styles.beforeRow : undefined}>
            <PullStatus refreshing={state.refreshing} result={pullResult(state.libs, state.error, state.pullMissed)} failure={failure} />
            <LibraryHeader compact={props.sidebar} total={all} needsYou={view.totals.needsYou} />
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
              shown={view.totals.shown + pages.length}
              total={all}
              names={view.names}
              onChange={changeFilter}
              onOpenFilter={() => setSheet("filter")}
              recent={
                recent ? { count: opened.entries.length, showing: opened.showing, onToggle: () => recent.show(!opened.showing) } : undefined
              }
            />
            {showNotify ? <NotifyCard /> : null}
            {showMoved ? <MovedNotices /> : null}
            <LibraryUsage refresh={pulls} />
            {view.query.trim() || opened.showing ? null : <KeysInLibrary />}
            {opened.showing ? (
              <RecentSection
                entries={opened.entries}
                libs={state.libs}
                query={view.query}
                rowRef={back.refOf}
                now={view.now}
                onOpen={openRecent}
                onRemove={(e) => undoable(S.libraryLater.recentRemoved, () => recent?.remove(e.url))}
                onClear={() => undoable(S.libraryLater.recentCleared, () => recent?.clear())}
              />
            ) : null}
            {/* An unreachable source says so once: in the empty state, or the quiet line at the foot. */}
            <ErrorLine error={state.error} hidden={errorHidden} style={[styles.note, { color: colors.danger }]} />
            {props.sidebar || opened.showing || hideDrafts ? null : (
              <DraftRows phoneOnly={yours} now={view.now} again={pulls} query={view.query} onShown={setDraftsShown} />
            )}
            {requests.length ? <ShareRequestsHead /> : null}
            <ErrorLine error={shares.error} hidden={!!view.query.trim() || !!offline} style={[styles.note, { color: colors.danger }]} />
            {opened.showing ? null : <StillReading state={state} />}
            {rows.length && !opened.showing && nothingNeedsYou(state.libs, state.filter) ? (
              <LiveText testID="nothing-needs-you" style={[styles.note, { color: colors.text }]}>
                {S.library.nothingNeedsYou}
              </LiveText>
            ) : null}
            <ShareRequestRows requests={requests} sources={state.libs.length > 1} onOpen={setShareOpen} />
            <SharedPages
              pages={pages}
              sources={state.libs.length > 1}
              onOpenLink={props.onOpenLink}
              onChange={(id) => void shares.load(id)}
            />
          </View>
        }
        ListEmptyComponent={
          opened.showing ? undefined : starting ? (
            <EmptyState testID="library-loading" title={S.libraryLater.loading} />
          ) : signedOut.length ? (
            <SignedOut sources={signedOut} onSignIn={props.onSignIn} />
          ) : state.loading ? undefined : (sources.list?.length ?? 0) === 0 ? (
            <NoSources />
          ) : onlyMoved || ((draftsShown || pages.length) && empty.tone !== "offline") ? undefined : (
            <EmptyState key={empty.tone} testID="library-empty" title={empty.title} body={empty.body} tone={empty.tone} />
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
        onEndReached={opened.showing ? undefined : loadMore}
        onEndReachedThreshold={NEAR_END}
        {...loadAtEnd(() => !opened.showing && loadMore(), stoppedAt)}
        ListFooterComponent={
          <ListEnd room={covered + (room && room + CLEAR)} libs={state.libs} onMore={opened.showing ? undefined : loadMore} />
        }
      />
      {view.query.trim() || opened.showing ? null : <AgentPublishNotices onHeight={setCovered} />}
      {offlineLine ? (
        // Not as a pull does, whose line above the rows would move them.
        <OfflineLine
          text={offlineLine}
          above={covered}
          onRoom={setRoom}
          onRetry={() => {
            void sources.library.reload();
            shares.reload();
          }}
        />
      ) : null}
      <NewPill
        {...(!opened.showing && view.waiting)}
        above={covered + (offlineLine ? room : 0)}
        onPress={() => {
          const row = showNew();
          if (row) bring(row);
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

/** The requests share a frame, with a border at the top and bottom of the group. */
function ShareRequestRows(props: { requests: ReceivedShare[]; sources: boolean; onOpen: (r: ReceivedShare) => void }) {
  const { requests, sources, onOpen } = props;
  return requests.map((r, i) => (
    <ShareRequestRow
      key={`${r.sourceId}/${r.item.id}`}
      item={r.item}
      sourceName={sources ? r.sourceName : undefined}
      first={i === 0}
      last={i === requests.length - 1}
      onOpen={() => onOpen(r)}
    />
  ));
}

/** The list's end: room for what lies over it, and Load more. Folded rows add no height, so the end may never be reached by scrolling. */
function ListEnd({ room, libs, onMore }: { room: number; libs: ReturnType<typeof useLibrary>["libs"]; onMore?: () => void }) {
  return (
    <View testID="library-end" style={[styles.foot, { paddingBottom: room }]}>
      {onMore && libs.some((l) => l.reachable && l.view?.next) ? (
        <LinkButton testID="load-more" label={S.library.loadMore} onPress={onMore} />
      ) : null}
    </View>
  );
}

function MovedNotices() {
  const { sources } = useShell();
  return (
    <View style={styles.moved}>
      {sources.list?.map((s) => (
        <MovedNotice key={s.id} source={s} />
      ))}
    </View>
  );
}

function LibraryUsage({ refresh }: { refresh: number }) {
  const { sources, nav } = useShell();
  return sources.list?.map((s, _index, list) => {
    const conn = sources.conns?.[s.id];
    return conn?.signedIn && conn.client ? (
      <UsageReminder
        key={s.id}
        connection={conn}
        source={list.length > 1 ? sourceWords(list, s) : undefined}
        refresh={refresh}
        onSettings={() => nav({ type: "push", screen: { name: "source-setting", source: s.id, page: "server" } })}
      />
    ) : null;
  });
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  beforeRow: { paddingBottom: 10 },
  note: { fontFamily: MONO, fontSize: 13, paddingHorizontal: 16, paddingTop: 12 },
  moved: { paddingHorizontal: 16 },
  foot: { minHeight: 48, alignItems: "center" },
});
