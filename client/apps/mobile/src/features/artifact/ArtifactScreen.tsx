import { useMemo, useRef, useState, type ContextType, type ReactNode } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import {
  accessLabel,
  type AddressPlace,
  agentLabel,
  artifactCards,
  heardHas,
  invitedTo,
  keepComment,
  postPages,
  withoutAskedPart,
} from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { MentionCard } from "../sharing/MentionCard";
import { MentionQuestions } from "../sharing/MentionQuestions";
import { LitContext, useMentions } from "../sharing/useMentions";
import { PostWebView } from "./PostWebView";
import { ReplyPanel } from "./reply/ReplyPanel";
import { useApp, useSync } from "../../context";
import { withPictures } from "../../lib/drawingPictures";
import { hostPosts } from "../../lib/hostPosts";
import type { ReadingPlace } from "../../lib/readingPlace";
import { notSaved } from "../../lib/kept/files";
import { useTheme } from "../../theme";
import { EDGE_SWIPE_WIDE_WIDTH } from "../../ui/EdgeSwipe";
import { LinkButton } from "../../ui/LinkButton";
import { useWriters, WritersContext } from "./writers";
import { ArtifactBar } from "./ArtifactBar";
import { CommentSheet, type CommentTarget } from "./CommentSheet";
import { CommentsNotSent } from "./CommentsNotSent";
import { ArtifactHead } from "./ArtifactHead";
import { markersOf, roundTabs } from "./artifactView";
import { MemberCards } from "./member/MemberCards";
import { MemberSheets } from "./member/MemberSheets";
import { FilesOf } from "./member/SentFiles";
import { useMembership, type Member } from "./member/useMembership";
import { NotOpenHead } from "./NotOpenHead";
import { PagesBar } from "./PagesBar";
import { PickingBar } from "./PickingBar";
import { AnswerSheet } from "./questions/AnswerSheet";
import { QuestionBarOf } from "./questions/QuestionBarOf";
import { QuestionList } from "./questions/QuestionList";
import type { QuestionSheet } from "./questions/useAnswering";
import { useQuestions } from "./questions/useQuestions";
import { EditorsContext, useEditors } from "./Recipient";
import { RequestCards } from "./RequestCards";
import { scrollHandlers } from "./scrollHandlers";
import { StateNote } from "./StateNote";
import { useArchive } from "./useArchive";
import { useArtifactRequests } from "./useArtifactRequests";
import { useBlockComments } from "./useBlockComments";
import { useFilesOut } from "./useFilesOut";
import { useFullScreen } from "./useFullScreen";
import { useKeptFiles } from "./useKeptFiles";
import { useLibraryRow } from "./useLibraryRow";
import { useMarkRead } from "./useMarkRead";
import { useOpenAt } from "./useOpenAt";
import { useOpened } from "./useOpened";
import { usePostPages } from "./usePostPages";
import { usePullToRefresh } from "./usePullToRefresh";
import { aroundQuestionScroll, useQuestionScroll } from "./useQuestionScroll";
import { useReadingPlace } from "./useReadingPlace";
import { useScrollBack } from "./useScrollBack";
import { useRememberOpened } from "./useRememberOpened";
import { useShownPost, useUnsentMark } from "./useWords";

function useArtifactPeople(id: string, view: ThreadView | undefined) {
  const [dialog, setDialog] = useState<"people" | "leave" | null>(null);
  const row = useLibraryRow(id);
  const { roster, member, count, answering, pending, unsure, ask: askWhose } = useMembership(id, row);
  // Until it is known whose it is, it is read as somebody else's that you can only view.
  const received = !!member || pending;
  const viewsOnly = pending || (!!member && member.role !== "edit");
  const writers = useWriters(view, { owner: member?.owner, answering, attachTo: count !== undefined && !viewsOnly ? id : undefined });
  const openPeople = () => {
    // Nothing tells the others in it that somebody came or left, so it asks on opening.
    setDialog("people");
  };
  // Its agents are its owner's: who can edit is not yours to ask.
  const editors = useEditors(received ? undefined : view, !!member);
  const bar = {
    agentAccess: row ? accessLabel(row) || undefined : undefined,
    closePeople: !received && dialog === "people" ? () => setDialog(null) : undefined,
    received: member
      ? { edits: !viewsOnly, onPeople: openPeople, onLeave: () => setDialog("leave") }
      : pending
        ? { edits: false }
        : undefined,
  };
  return {
    bar,
    roster,
    row,
    member,
    count,
    pending,
    unsure,
    askWhose,
    received,
    viewsOnly,
    writers,
    editors,
    openPeople,
    dialog,
    setDialog,
  };
}

function useAnswerable(
  view: ThreadView | undefined,
  postId: string | undefined,
  received: boolean,
  viewsOnly: boolean,
  owner?: Member["owner"],
) {
  // What is yours to answer: in somebody else's artifact open questions and your own answers, and only when you can edit it.
  return useMemo(() => {
    if (!view || !received) return view;
    if (viewsOnly) return { ...view, questions: [] };
    const others = new Set(
      artifactCards(view, postId, owner)
        .answered.filter((c) => !c.reply.author?.you)
        .map((c) => c.question.id),
    );
    return { ...view, questions: view.questions.filter((q) => !others.has(q.id)) };
  }, [view, received, viewsOnly, owner, postId]);
}

/** The reply sheet, open; at: the comment whose pin was tapped. */
interface ReplySheet {
  at?: string;
}

interface ArtifactScreenProps {
  id: string;
  sourceName?: string;
  /** The version and page a link names; another link is another object. Or the number of the version to open with. */
  at?: AddressPlace | number;
  /** Where you were on this screen, written to while it shows. */
  place?: ReadingPlace;
  /** A web page fills the screen, or no longer does. It must keep its identity. */
  onFullScreen?: (on: boolean) => void;
  bar: { onBack: () => void; sidebar?: { shown: boolean; toggle: () => void; needsYou: number } };
}

function useThreadState(id: string) {
  const syncState = useSync();
  const view: ThreadView | undefined = syncState.threads[id];
  const unavailable = syncState.unavailable[id];
  return { view, unavailable, offline: syncState.connection === "offline" };
}

/** The version's pages as the screen draws them: a question on its card isn't said again as a part. */
function usePosts(shown: Parameters<typeof hostPosts>[0], view: ThreadView | undefined, viewsOnly: boolean) {
  const { questions, replies, posts } = view ?? {};
  const drawn = useMemo(
    () => shown && withoutAskedPart(withPictures(shown, posts ?? []), questions ?? [], replies ?? []),
    [shown, posts, questions, replies],
  );
  return useMemo(
    () => hostPosts(drawn, view?.thread.kind, !viewsOnly, !!view?.origin),
    [drawn, view?.thread.kind, viewsOnly, view?.origin],
  );
}

/**
 * One artifact: its header, round tabs, what the agent asks, then the chosen round in the locked-down viewer.
 * One scroll view holds all of it, so only the question bar stays in sight. A web page or picture in full screen hides
 * the rest.
 */
export function ArtifactScreen(props: ArtifactScreenProps) {
  const { colors } = useTheme();
  const { client, sync, serverUrl, sourceId } = useApp();
  const { view, unavailable, offline } = useThreadState(props.id);
  const [panel, setPanel] = useState<ReplySheet | null>(null);
  const [picking, setPicking] = useState<string | null>(null);
  const [sheet, setSheet] = useState<QuestionSheet | null>(null);
  const [comment, setComment] = useState<CommentTarget | null>(null);
  const full = useFullScreen(props.onFullScreen);
  const { place, linked } = useReadingPlace(props.place, props.at);
  const back = useScrollBack(place, (y) => full.scroll.current?.scrollTo({ y, animated: false }));
  // Hidden, not removed: a half-written answer stays, and the WebView does not reload.
  const around = full.on && styles.hidden;
  const people = useArtifactPeople(props.id, view);
  const { row, member, count, pending, unsure, askWhose, received, viewsOnly, writers, editors, openPeople, dialog, setDialog } = people;
  const mentions = useMentions({ client, sync }, view ? props.id : undefined, people, askWhose);
  const agentAsked = mentions.data?.questions.some((q) => q.by_kind === "agent");
  const req = useArtifactRequests(props.id, view ? (view.posts.at(-1)?.id ?? null) : undefined, agentAsked);
  useMarkRead(props.id, view);
  useUnsentMark(props.id, view);
  useRememberOpened(props.id, view?.thread.title, row);

  const { error, unreached, setFailure } = useOpened(sync, props.id, { has: view !== undefined, offline });

  const all = useMemo(() => view?.posts ?? [], [view?.posts]);
  // A new round moves the tabs to it unless another was picked, something is written here, or a picture or page fills the screen.
  const {
    shown,
    pick: setRound,
    newer,
    showNewer,
  } = useShownPost(view, full.on || !!panel || !!picking || !!comment || !!sheet, place, member?.owner);
  const mine = useAnswerable(view, shown?.id, received, viewsOnly, member?.owner);
  // Where the questions at the top and the page start, to scroll to a question.
  const topAt = useRef(0);
  const pageAt = useRef(0);
  const agent = view ? agentLabel(view.thread.agent) : "the agent";
  const pages = usePostPages(full, { id: shown?.id, pages: postPages(shown), latest: shown === all.at(-1) }, place);
  const toQuestion = useQuestionScroll({ scrollTo: full.scrollTo, topAt, pageAt, giveUp: [pages.giveUp, back.onDrag], jumps: !!pages.nav });
  const guarded = aroundQuestionScroll(toQuestion, { viewer: pages.viewer, onDrag: back.onDrag, onFull: full.set });
  const qs = useQuestions({
    view: mine,
    page: pages.current,
    postId: shown?.id,
    agent,
    editors,
    writers,
    place,
    setSheet,
    toTop: toQuestion.toTop,
    seek: toQuestion.seek,
    screen: { topAt, pageAt, going: toQuestion.going },
  });
  const posts = usePosts(shown, view, viewsOnly);
  const markers = useMemo(() => markersOf(view?.replies ?? []), [view?.replies]);
  const blocks = useBlockComments(view, shown, comment, setComment, setPicking, { viewsOnly, shared: !!member || (count ?? 1) > 1 });
  const refresh = () => sync.refreshThread(props.id).then(() => setFailure(undefined), setFailure);
  const pull = usePullToRefresh(!full.on, refresh);
  const archive = useArchive(props.id, () => void refresh());
  const filesOf = received ? props.id : undefined;
  const kept = useKeptFiles(pending && !unsure ? undefined : shown?.attachments, filesOf);
  const out = useFilesOut(shown?.attachments, kept.resolveFile, kept.copyKept);
  useOpenAt(props.at === linked ? undefined : props.at, all, setRound, pages.goTo);
  const note = { offline, source: props.sourceName, error: error || req.error, missing: notSaved(kept.notKept) };

  const t = view?.thread;
  // A comment can wait where something is sent later: your decision, or answers.
  const canCollect =
    qs.canQueue &&
    (!!(mine && artifactCards(mine, shown?.id).reviews.length) || qs.asked.some((a) => a.state === "open" || a.state === "waiting"));
  const cards = view &&
    mine && {
      view: mine,
      postId: shown?.id,
      questions: qs,
      requests: received && !member?.agents ? { ...req, requests: [] } : req,
      onChanged: () => void refresh(),
      onVersion: setRound,
      onComment: blocks.pickPart,
      onList: () => setSheet({ name: "list" }),
      onTop: (y: number, height: number) => {
        topAt.current = y;
        qs.inView.onTopHeight(height);
      },
    };
  const tabs = roundTabs(all, view?.questions, t?.title, t?.kind);
  const screen = (
    <View style={[styles.root, { backgroundColor: colors.bg }]}>
      <View testID="artifact-bar" style={around}>
        <ArtifactBar
          {...props.bar}
          {...pages.bar(props.bar.onBack)}
          view={view}
          version={shown?.seq}
          onReply={() => setPanel({})}
          onComment={blocks.pickPart}
          onChanged={() => void refresh()}
          {...people.bar}
          canTrace={!received && count !== undefined && heardHas(client, "member-agents")}
        />
        <PagesBar nav={pages.nav} />
      </View>
      <View style={around}>
        <QuestionBarOf questions={qs} onList={() => setSheet({ name: "list" })} />
        <CommentsNotSent
          view={viewsOnly ? undefined : view}
          held={!!comment || !!panel || !!picking}
          onOpen={({ postId, place: at }) => {
            if (postId !== shown?.id) setRound(postId);
            return at ? setComment({ postId, ...at }) : setPanel({});
          }}
        />
      </View>
      {picking ? <PickingBar onCancel={() => setPicking(null)} /> : null}
      {!t ? (
        <NotOpenHead
          unreached={unreached}
          title={row?.title}
          source={props.sourceName}
          member={member}
          error={
            pending && unavailable?.kind === "not_found" ? "This artifact may have been deleted or is no longer shared with you." : error
          }
          unavailable={unavailable}
        />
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
            refreshControl={pull}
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
                member={member}
                count={mentions.count}
                invited={invitedTo(mentions.roster)}
                pending={pending}
                onPeople={openPeople}
                onChanged={() => void refresh()}
              />
              <StateNote {...note} retryRequests={!error && member?.agents ? req.reload : undefined} />
              {unsure ? (
                <View style={styles.retry}>
                  <LinkButton label="Try again" onPress={() => askWhose()} />
                </View>
              ) : null}
              {cards && view && (member || unsure) ? <MemberCards {...cards} whole={view} edits={!viewsOnly} /> : null}
              <MentionQuestions mentions={mentions} sessionOf={req.sessionOf} />
              {cards && !received ? <RequestCards {...cards} /> : null}
            </View>
            {pending && !unsure ? (
              <NotOpenHead unreached={false} error="" />
            ) : (
              <PostWebView
                serverUrl={serverUrl}
                posts={posts}
                markers={markers}
                resolveFile={kept.resolveFile}
                away={kept.away}
                viewer={kept.viewer}
                part={kept.part}
                openKept={(sha256) => void kept.openKept(sha256)}
                readKept={kept.readKept}
                {...out}
                commenting={!!comment}
                questions={qs.placed}
                questionCounts={qs.counts}
                onQuestion={qs.act}
                onUnplaced={qs.unplaced}
                onPlaces={qs.inView.onPlaces}
                find={qs.find}
                pickFor={picking}
                onMarker={(id) => setPanel({ at: id })}
                {...blocks.page}
                {...guarded.viewer}
                full={full.on}
                edge={props.bar.sidebar?.shown === false ? EDGE_SWIPE_WIDE_WIDTH : 0}
              />
            )}
          </ScrollView>
          {mine && !pending ? (
            <ReplyPanel
              view={view ?? mine}
              role={member?.role}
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
            {...blocks.sheet}
            received={received}
            onClose={() => setComment(null)}
            onSent={() => void refresh()}
            onQueue={canCollect ? (at, text, to, files) => keepComment(qs.store, at.postId, { text, spot: at.spot, to, files }) : undefined}
          />
          <QuestionList questions={qs} post={shown} visible={sheet?.name === "list"} onClose={() => setSheet(null)} />
          <AnswerSheet questions={qs} sheet={sheet} onClose={() => setSheet(null)} />
          {member ? (
            <MemberSheets
              source={sourceId}
              artifact={{ ...member, id: props.id, title: t.title }}
              onChanged={askWhose}
              open={dialog}
              onOpen={setDialog}
              onLeft={props.bar.onBack}
            />
          ) : null}
        </>
      )}
    </View>
  );
  return (
    <ArtifactAround files={filesOf} editors={editors} writers={writers} mentions={mentions}>
      {screen}
    </ArtifactAround>
  );
}

/** What every part of the artifact can ask for: its files, who edits and writes, and the names in its text. */
function ArtifactAround(props: {
  files: ContextType<typeof FilesOf>;
  editors: ContextType<typeof EditorsContext>;
  writers: ContextType<typeof WritersContext>;
  mentions: ReturnType<typeof useMentions>;
  children: ReactNode;
}) {
  const { person, lit } = props.mentions;
  return (
    <FilesOf.Provider value={props.files}>
      <EditorsContext.Provider value={props.editors}>
        <WritersContext.Provider value={props.writers}>
          <LitContext.Provider value={lit}>
            {props.children}
            {person ? <MentionCard key={person.person?.id} mentions={props.mentions} /> : null}
          </LitContext.Provider>
        </WritersContext.Provider>
      </EditorsContext.Provider>
    </FilesOf.Provider>
  );
}

const styles = StyleSheet.create({
  root: { flex: 1 },
  fill: { flex: 1 },
  hidden: { display: "none" },
  retry: { paddingHorizontal: 14, alignSelf: "flex-start" },
  whole: { flexGrow: 1 },
  content: { paddingBottom: 40 },
});
