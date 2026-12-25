import { useEffect, useMemo, useRef, useState } from "react";
import { RefreshControl, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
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
import { ArtifactBar } from "./ArtifactBar";
import { CommentSheet, type CommentTarget } from "./CommentSheet";
import { ArtifactHead } from "./ArtifactHead";
import { markersOf, roundTabs } from "./artifactView";
import { PagesBar } from "./PagesBar";
import { PickingBar } from "./PickingBar";
import { AnswerSheet } from "./questions/AnswerSheet";
import { QuestionBar } from "./questions/QuestionBar";
import { QuestionList } from "./questions/QuestionList";
import { ALL, type QuestionSheet } from "./questions/useAnswering";
import { useQuestions } from "./questions/useQuestions";
import { EditorsContext, useEditors } from "./Recipient";
import { RequestCards } from "./RequestCards";
import { UnreachedHead } from "./UnreachedHead";
import { useArchive } from "./useArchive";
import { useArtifactRequests } from "./useArtifactRequests";
import { useFullScreen } from "./useFullScreen";
import { useKeptFiles } from "./useKeptFiles";
import { useMarkRead } from "./useMarkRead";
import { useOpenAt } from "./useOpenAt";
import { usePostPages } from "./usePostPages";
import { useQuestionScroll } from "./useQuestionScroll";
import { useReadingPlace } from "./useReadingPlace";
import { useScrollBack } from "./useScrollBack";
import { useRememberOpened } from "./useRememberOpened";
import { useShownPost, useUnsentMark } from "./useWords";

// With a saved artifact on screen, the saved line says the source is out of reach: no error to outlast it. One that
// was gone and is back has none either.
function shownError(failure: unknown, has: boolean): string {
  const quiet = failure === undefined || (has && failure instanceof ApiError && (failure.offline || failure.kind === "not_found"));
  return quiet ? "" : errorText(failure);
}

/**
 * One artifact: its header, round tabs, what the agent asks, then the chosen round in the locked-down viewer.
 * One scroll view holds all of it, so only the question bar stays in sight. A web page in full screen hides the rest.
 */
export function ArtifactScreen(props: {
  id: string;
  sourceName?: string;
  /** The version and page a link names; another link is another object. */
  at?: AddressPlace;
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
  const [panel, setPanel] = useState(false);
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
  const latest = all[all.length - 1];
  // A new round arriving moves the tabs to it unless another round was picked, or something is being written here.
  const { shown, pick: setRound, newer, showNewer } = useShownPost(view, panel || !!picking || !!comment || !!sheet, place);
  // Where the questions at the top and the page start, to scroll to a question.
  const topAt = useRef(0);
  const pageAt = useRef(0);
  const agent = view ? agentLabel(view.thread.agent) : "the agent";
  const pages = usePostPages(full, { id: shown?.id, pages: postPages(shown), latest: shown === latest }, place);
  const toQuestion = useQuestionScroll({
    scrollTo: full.scrollTo,
    topAt: () => topAt.current,
    pageAt: () => pageAt.current,
    giveUp: () => {
      pages.giveUp();
      back.onDrag();
    },
    jumps: pages.nav !== null,
  });
  const qs = useQuestions({ view, postId: shown?.id, agent, editors, place, setSheet, toTop: toQuestion.toTop, seek: toQuestion.seek });
  const pickPart = shown ? () => setPicking(shown.id) : undefined;
  const posts: HostPost[] = useMemo(
    () => (shown ? [{ id: shown.id, title: shown.title, summary_html: shown.summary_html, attachments: shown.attachments }] : []),
    [shown],
  );
  const markers = useMemo(() => markersOf(view?.replies ?? []), [view?.replies]);
  const refresh = () => sync.refreshThread(props.id).then(() => setFailure(undefined), setFailure);
  const archive = useArchive(props.id, () => void refresh());
  const kept = useKeptFiles(shown?.attachments);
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
          onReply={() => setPanel(true)}
          onComment={pickPart}
          onChanged={() => void refresh()}
        />
        <PagesBar nav={pages.nav} />
      </View>
      {qs.bar.show ? (
        <View style={around}>
          <QuestionBar
            text={qs.bar.text}
            onPrevious={qs.previous}
            onNext={qs.next}
            onList={() => setSheet({ name: "list" })}
            waiting={qs.waiting}
            sending={qs.busy === ALL}
            held={!!qs.held}
            error={qs.waiting ? qs.errors[ALL] || qs.held : ""}
            onSendAll={() => void qs.sendAll()}
          />
        </View>
      ) : null}
      {picking ? <PickingBar onCancel={() => setPicking(null)} /> : null}
      {!t && unreached ? (
        <UnreachedHead title={row?.title} sourceName={props.sourceName} />
      ) : !t ? (
        <Text style={[styles.note, { color: error || unavailable ? colors.danger : colors.muted }]}>
          {error || (unavailable ? errorText(unavailable) : "Loading…")}
        </Text>
      ) : (
        <>
          {/* "handled": with the keyboard up, the first tap on Send sends instead of only closing the keyboard. */}
          <ScrollView
            ref={full.scroll}
            testID="artifact-scroll"
            style={styles.fill}
            contentContainerStyle={full.on ? styles.whole : styles.content}
            scrollEnabled={!full.on}
            onLayout={(e) => back.onLayout(e.nativeEvent.layout.height)}
            onTouchStart={toQuestion.stop}
            onScrollBeginDrag={() => {
              toQuestion.stop();
              back.onDrag();
            }}
            onScroll={(e) => {
              pages.onScroll(e.nativeEvent.contentOffset.y);
              if (!full.on) back.onScroll(e.nativeEvent.contentOffset.y);
            }}
            scrollEventThrottle={64}
            onContentSizeChange={(_, h) => {
              pages.onContentSizeChange();
              if (!full.on && toQuestion.onSize()) return;
              back.onSize(h);
            }}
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
              {offline ? (
                <Text testID="artifact-saved" style={[styles.note, { color: colors.muted }]}>
                  Can&apos;t reach {props.sourceName ?? "the source"}. Showing what was saved.
                  {missing ? ` ${missing}` : ""}
                </Text>
              ) : error || req.error ? (
                <Text style={[styles.note, { color: colors.danger }]}>{error || req.error}</Text>
              ) : missing ? (
                <Text testID="artifact-not-saved" style={[styles.note, { color: colors.muted }]}>
                  {missing}
                </Text>
              ) : null}
              <RequestCards
                view={view}
                postId={shown?.id}
                questions={qs}
                requests={req}
                onChanged={() => void refresh()}
                onVersion={setRound}
                onComment={pickPart}
                onList={() => setSheet({ name: "list" })}
                onTop={(y) => (topAt.current = y)}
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
              questions={qs.placed}
              onQuestion={qs.act}
              onUnplaced={qs.unplaced}
              find={qs.find}
              onWhere={toQuestion.onWhere}
              pickFor={picking}
              {...pages.viewer}
              onPage={(m) => {
                toQuestion.onPageMoved();
                pages.viewer.onPage(m);
              }}
              onScrollBy={(px) => {
                toQuestion.onPageMoved();
                pages.viewer.onScrollBy(px);
              }}
              onDraw={() => {
                toQuestion.stop();
                pages.viewer.onDraw();
              }}
              full={full.on}
              onFull={(on) => {
                if (on) toQuestion.stop();
                full.set(on);
              }}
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
              visible={panel}
              onClose={() => setPanel(false)}
              onSent={() => void refresh()}
              onShow={(postId, place) => {
                setPanel(false);
                setRound(postId);
                pages.goTo(postId, place, "push");
              }}
            />
          ) : null}
          <CommentSheet
            target={comment}
            post={all.find((p) => p.id === comment?.postId)}
            agent={agent}
            onClose={() => setComment(null)}
            onSent={() => void refresh()}
            onQueue={canCollect ? (at, text, to) => keepComment(qs.store, at.postId, { text, spot: at.spot, to }) : undefined}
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
