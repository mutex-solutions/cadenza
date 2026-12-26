import { useEffect, useMemo, useRef, useState } from "react";
import { RefreshControl, ScrollView, StyleSheet, View } from "react-native";
import { agentLabel, artifactCards, followSessions, keepComment, postPages, type AddressPlace, type RowItem } from "@cadenza/app-state";
import { useLibrary } from "../../app/shell";
import type { ThreadView } from "@cadenza/app-transport/api";
import { PostWebView } from "./PostWebView";
import { ReplyPanel } from "./reply/ReplyPanel";
import { ApiError } from "@cadenza/app-transport";
import { errorText, useApp, useSync } from "../../context";
import type { HostPost } from "../../lib/bridge";
import type { ReadingPlace } from "../../lib/readingPlace";
import { notSaved } from "../../lib/kept/files";
import { MONO, useTheme } from "../../theme";
import { EDGE_SWIPE_WIDE_WIDTH } from "../../ui/EdgeSwipe";
import { LiveText } from "../../ui/spoken";
import { ArtifactBar } from "./ArtifactBar";
import { CommentSheet, type CommentTarget } from "./CommentSheet";
import { ArtifactHead } from "./ArtifactHead";
import { hasReader, markersOf, roundTabs } from "./artifactView";
import { PagesBar } from "./PagesBar";
import { PickingBar } from "./PickingBar";
import { AnswerSheet } from "./questions/AnswerSheet";
import { QuestionBar } from "./questions/QuestionBar";
import { QuestionList } from "./questions/QuestionList";
import { ALL, type QuestionSheet } from "./questions/useAnswering";
import { useQuestions } from "./questions/useQuestions";
import { EditorsContext, useEditors } from "./Recipient";
import { RequestCards } from "./RequestCards";
import { scrollHandlers } from "./scrollHandlers";
import { StateNote } from "./StateNote";
import { UnreachedHead } from "./UnreachedHead";
import { useArchive } from "./useArchive";
import { useArtifactRequests } from "./useArtifactRequests";
import { useFilesOut } from "./useFilesOut";
import { useFullScreen } from "./useFullScreen";
import { useKeptFiles } from "./useKeptFiles";
import { useMarkRead } from "./useMarkRead";
import { useOpenAt } from "./useOpenAt";
import { usePostPages } from "./usePostPages";
import { aroundQuestionScroll, useQuestionScroll } from "./useQuestionScroll";
import { useReadingPlace } from "./useReadingPlace";
import { useScrollBack } from "./useScrollBack";
import { useRememberOpened } from "./useRememberOpened";
import { useShownPost, useUnsentMark } from "./useWords";

/** The reply sheet, open; at: the comment whose pin was tapped. */
interface ReplySheet {
  at?: string;
}

// With a saved artifact on screen, the saved line says the source is out of reach: no error to outlast it. One that
// was gone and is back has none either.
function shownError(failure: unknown, has: boolean): string {
  const quiet = failure === undefined || (has && failure instanceof ApiError && (failure.offline || failure.kind === "not_found"));
  return quiet ? "" : errorText(failure);
}

/**
 * One artifact: its header, round tabs, what the agent asks, then the chosen round in the locked-down viewer.
 * One scroll view holds all of it, so only the question bar stays in sight. A web page or picture in full screen hides
 * the rest.
 */
export function ArtifactScreen(props: {
  id: string;
  sourceName?: string;
  /** The version and page a link names; another link is another object. Or the number of the version to open with. */
  at?: AddressPlace | number;
  /** Where you were on this screen, written to while it shows. */
  place?: ReadingPlace;
  /** A web page fills the screen, or no longer does. It must keep its identity. */
  onFullScreen?: (on: boolean) => void;
  bar: { onBack: () => void; sidebar?: { shown: boolean; toggle: () => void; needsYou: number } };
}) {
  const { colors } = useTheme();
  const { sync, serverUrl } = useApp();
  const syncState = useSync();
  const view: ThreadView | undefined = syncState.threads[props.id];
  const unavailable = syncState.unavailable[props.id];
  const [failure, setFailure] = useState<unknown>();
  const [panel, setPanel] = useState<ReplySheet | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [picking, setPicking] = useState<string | null>(null);
  const [sheet, setSheet] = useState<QuestionSheet | null>(null);
  const [comment, setComment] = useState<CommentTarget | null>(null);
  const full = useFullScreen(props.onFullScreen);
  const { place, linked } = useReadingPlace(props.place, props.at);
  const back = useScrollBack(place, (y) => full.scroll.current?.scrollTo({ y, animated: false }));
  // Hidden, not removed: a half-written answer stays, and the WebView does not reload.
  const around = full.on && styles.hidden;
  const req = useArtifactRequests(props.id, view);
  // The library row carries what the thread doesn't: the template, the repo and the session.
  const lib = useLibrary();
  const listed = useMemo(
    () => lib.libs.flatMap((l) => l.items).find((x) => x.id === props.id) as RowItem | undefined,
    [lib.libs, props.id],
  );
  // Answering can take the row out of a filtered library: what it said still holds.
  const lastRow = useRef(listed);
  if (listed) lastRow.current = listed;
  const row = listed ?? lastRow.current;
  const editors = useEditors(view);
  useMarkRead(props.id, view);
  useUnsentMark(props.id, view);
  useRememberOpened(props.id, view?.thread.title, row);

  const offline = syncState.connection === "offline";
  const has = view !== undefined;
  const error = shownError(failure, has);

  useEffect(() => {
    sync.openThread(props.id).catch(setFailure);
  }, [sync, props.id]);
  useEffect(() => followSessions(sync, props.id), [sync, props.id]);
  // One that wasn't saved loads by itself once the source is back.
  const unreached = !has && failure instanceof ApiError && failure.offline;
  useEffect(() => {
    if (unreached && !offline) sync.openThread(props.id).then(() => setFailure(undefined), setFailure);
  }, [sync, props.id, unreached, offline]);

  const all = useMemo(() => view?.posts ?? [], [view?.posts]);
  // A new round moves the tabs to it unless another was picked, something is written here, or a picture or page fills the screen.
  const { shown, pick: setRound, newer, showNewer } = useShownPost(view, full.on || !!panel || !!picking || !!comment || !!sheet, place);
  // Where the questions at the top and the page start, to scroll to a question.
  const topAt = useRef(0);
  const pageAt = useRef(0);
  const agent = view ? agentLabel(view.thread.agent) : "the agent";
  const pages = usePostPages(full, { id: shown?.id, pages: postPages(shown), latest: shown === all.at(-1) }, place);
  const toQuestion = useQuestionScroll({ scrollTo: full.scrollTo, topAt, pageAt, giveUp: [pages.giveUp, back.onDrag], jumps: !!pages.nav });
  const guarded = aroundQuestionScroll(toQuestion, { viewer: pages.viewer, onDrag: back.onDrag, onFull: full.set });
  const qs = useQuestions({
    view,
    postId: shown?.id,
    agent,
    editors,
    place,
    setSheet,
    toTop: toQuestion.toTop,
    seek: toQuestion.seek,
    screen: { topAt, pageAt, going: toQuestion.going },
  });
  const pickPart = shown ? () => setPicking(shown.id) : undefined;
  const posts: HostPost[] = useMemo(
    () => (shown ? [{ id: shown.id, title: shown.title, summary_html: shown.summary_html, attachments: shown.attachments }] : []),
    [shown],
  );
  const markers = useMemo(() => markersOf(view?.replies ?? []), [view?.replies]);
  const refresh = () => sync.refreshThread(props.id).then(() => setFailure(undefined), setFailure);
  const archive = useArchive(props.id, () => void refresh());
  const kept = useKeptFiles(shown?.attachments);
  const out = useFilesOut(shown?.attachments, kept.resolveFile, kept.copyKept);
  useOpenAt(props.at === linked ? undefined : props.at, all, setRound, pages.goTo);
  const missing = notSaved(kept.notKept);

  const t = view?.thread;
  // A comment can wait where something is sent later: your decision, or answers.
  const canCollect =
    qs.canQueue &&
    (!!(view && artifactCards(view, shown?.id).reviews.length) || qs.asked.some((a) => a.state === "open" || a.state === "waiting"));
  const tabs = roundTabs(all, view?.questions, t?.title);
  const screen = (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <View testID="artifact-bar" style={around}>
        <ArtifactBar
          {...props.bar}
          {...pages.bar(props.bar.onBack)}
          view={view}
          version={shown?.seq}
          onReply={() => setPanel({})}
          onComment={pickPart}
          onChanged={() => void refresh()}
        />
        <PagesBar nav={pages.nav} />
      </View>
      {qs.bar.show ? (
        <View style={around}>
          <QuestionBar
            text={qs.bar.text}
            quiet={qs.inView.quiet}
            onPrevious={qs.previous}
            onNext={qs.next}
            onList={() => setSheet({ name: "list" })}
            waiting={qs.waiting}
            sending={qs.busy === ALL}
            held={!!qs.held}
            error={qs.waiting ? qs.failed || (qs.heldQuietly ? "" : qs.held) : ""}
            note={qs.offline || (qs.heldQuietly ? qs.held : "")}
            onSendAll={() => void qs.sendAll()}
          />
        </View>
      ) : null}
      {picking ? <PickingBar onCancel={() => setPicking(null)} /> : null}
      {!t && unreached ? (
        <UnreachedHead title={row?.title} sourceName={props.sourceName} />
      ) : !t ? (
        <LiveText quiet={!error && !unavailable} style={[styles.note, { color: error || unavailable ? colors.danger : colors.muted }]}>
          {error || (unavailable ? errorText(unavailable) : "Loading…")}
        </LiveText>
      ) : (
        <>
          {/* "handled": with the keyboard up, the first tap on Send sends instead of only closing the keyboard. */}
          <ScrollView
            ref={full.scroll}
            testID="artifact-scroll"
            style={styles.fill}
            contentContainerStyle={full.on ? styles.whole : styles.content}
            scrollEnabled={!full.on}
            {...scrollHandlers({ full: full.on, back, pages, inView: qs.inView, toQuestion, list: guarded.list })}
            scrollEventThrottle={64}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="interactive"
            refreshControl={
              <RefreshControl
                enabled={!full.on}
                refreshing={refreshing}
                tintColor={colors.muted}
                onRefresh={() => {
                  setRefreshing(true);
                  void refresh().finally(() => setRefreshing(false));
                }}
              />
            }
          >
            <View testID="artifact-around" style={around} onLayout={(e) => (pageAt.current = e.nativeEvent.layout.height)}>
              <ArtifactHead
                view={view}
                sourceName={props.sourceName}
                row={row}
                tabs={tabs}
                shownId={shown?.id}
                onVersion={setRound}
                newer={newer}
                onNewer={showNewer}
                onRestore={() => archive(false)}
                onChanged={() => void refresh()}
              />
              <StateNote offline={offline} source={props.sourceName} error={error || req.error} missing={missing} />
              <RequestCards
                view={view}
                postId={shown?.id}
                questions={qs}
                requests={req}
                onChanged={() => void refresh()}
                onVersion={setRound}
                onComment={pickPart}
                onList={() => setSheet({ name: "list" })}
                onTop={(y, height) => {
                  topAt.current = y;
                  qs.inView.onTopHeight(height);
                }}
              />
            </View>
            <PostWebView
              serverUrl={serverUrl}
              posts={posts}
              markers={markers}
              resolveFile={kept.resolveFile}
              viewer={kept.viewer}
              part={kept.part}
              openKept={(sha256) => void kept.openKept(sha256)}
              readKept={kept.readKept}
              {...out}
              comments={!view.origin && hasReader(t, shown)}
              commenting={!!comment}
              questions={qs.placed}
              onQuestion={qs.act}
              onUnplaced={qs.unplaced}
              onPlaces={qs.inView.onPlaces}
              find={qs.find}
              pickFor={picking}
              onMarker={(id) => setPanel({ at: id })}
              {...guarded.viewer}
              full={full.on}
              edge={props.bar.sidebar?.shown === false ? EDGE_SWIPE_WIDE_WIDTH : 0}
              onSpot={(postId, spot) => {
                setPicking(null);
                if (spot) setComment({ postId, spot });
              }}
            />
          </ScrollView>
          {view ? (
            <ReplyPanel
              view={view}
              postId={shown?.id}
              questions={qs}
              visible={!!panel}
              at={panel?.at}
              onClose={() => setPanel(null)}
              onSent={() => void refresh()}
              onShow={(postId, place) => {
                setPanel(null);
                setRound(postId);
                pages.goTo(postId, place, "push");
              }}
            />
          ) : null}
          <CommentSheet
            target={comment}
            post={all.find((p) => p.id === comment?.postId)}
            agent={agent}
            overPicture={full.on}
            onClose={() => setComment(null)}
            onSent={() => void refresh()}
            onQueue={canCollect ? (at, text, to, files) => keepComment(qs.store, at.postId, { text, spot: at.spot, to, files }) : undefined}
          />
          <QuestionList questions={qs} post={shown} visible={sheet?.name === "list"} onClose={() => setSheet(null)} />
          <AnswerSheet questions={qs} sheet={sheet} onClose={() => setSheet(null)} />
        </>
      )}
    </View>
  );
  return <EditorsContext.Provider value={editors}>{screen}</EditorsContext.Provider>;
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  fill: { flex: 1 },
  hidden: { display: "none" },
  whole: { flexGrow: 1 },
  content: { paddingBottom: 40 },
  note: { fontFamily: MONO, fontSize: 14, padding: 16 },
});
