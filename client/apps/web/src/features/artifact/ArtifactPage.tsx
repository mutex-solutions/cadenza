import { BlockButton } from "../../app/BlockButton.tsx";
import { memo, Suspense, useContext, useRef, useState, useSyncExternalStore } from "react";
import {
  agentLabel,
  archivedLine,
  artifactCrumbs,
  artifactMeta,
  holdsOnlyQuestions,
  invitedTo,
  leaveWords,
  isOwnArtifact,
  isYours,
  namedByItsText,
  commenting,
  hasReader,
  ruleLabel,
  unpublishedLine,
  versionBy,
} from "@cadenza/app-state";
import type { RowItem } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Dialog, ErrorText } from "@cadenza/ui-web";
import { navigate, PathBase } from "../../app/router.tsx";
import { lazy, LoadingBoundary } from "../../app/lazy.ts";
import { useServices } from "../../app/services.tsx";
import { useSourceHere } from "../sources/useSourceHere.ts";
import { OpenInCadenza } from "../links/OpenInCadenza.tsx";
import { RoundTabs } from "./ArtifactBody.tsx";
import { ArtifactDialogs } from "./ArtifactDialogs.tsx";
import { DrawingTools } from "./drawing/DrawingTools.tsx";
import { DrawingActions, useDrawingActions } from "./drawing/actions.ts";
import { ArtifactHeader } from "./ArtifactHeader.tsx";
import { useOpenPlace } from "./comments/useOpenPlace.ts";
import { useArtifactCommands } from "./useArtifactCommands.ts";
import { useArtifactFeedback } from "./useArtifactFeedback.ts";
import { ArtifactLoading } from "./ArtifactLoading.tsx";
import type { DialogName } from "./menuItems.ts";
import { OriginLine } from "./OriginLine.tsx";
import { MemberLine } from "./member/MemberLine.tsx";
import Mentions from "./mentions/Mentions.tsx";
import { AccessLines } from "./member/AccessLines.tsx";
import { ClosedNoteLine } from "./note/ClosedNoteLine.tsx";
import { useEditorAhead } from "./note/fetchEditor.ts";
import { KeptInNoteLine } from "./drawing/KeptInNoteLine.tsx";
import { FilesOf, useMembership } from "./member/useMembership.ts";
import { placeQuery } from "./post/pagesHost.ts";
import { artifactPath, editPath } from "./paths.ts";
import { PutBack } from "./PutBack.tsx";
import { Reading } from "./Reading.tsx";
import { useUnsentMark } from "./useArchiveMarks.ts";
import { useArtifactAccess } from "./useArtifactAccess.ts";
import { useArtifactView } from "./useArtifactView.ts";
import { useCanTrace } from "./useCanTrace.ts";
import { usePictures } from "./usePictures.tsx";
import { useRememberOpened } from "./useRememberOpened.ts";
import { useShownPost } from "./useShownPost.ts";
import { useVersionInAddress } from "./useVersionInAddress.ts";
import { useWidth } from "./width.ts";
import { useWriters, WritersContext } from "./writers.ts";
import { WidthButton } from "./WidthButton.tsx";
import "./artifact.css";

// Load the roster with the artifact. It watches the column for new prose on version switches.
const ArtifactMentions = memo(Mentions);

// Opened now and then: they load on use.
const PeopleList = lazy(() => import("./member/MemberDialogs.tsx").then((m) => ({ default: m.PeopleList })));
const LeaveDialog = lazy(() => import("./member/MemberDialogs.tsx").then((m) => ({ default: m.LeaveDialog })));

/** The path without the title, in one line for narrow screens: "Home · vm0 · shop-web". */
function whereLine(crumbs: ReturnType<typeof artifactCrumbs>): string {
  return crumbs
    .slice(0, -1)
    .map((c) => c.label)
    .join(" · ");
}

/** What its row in the library knows it was made of. */
const madeOf = (row?: RowItem) => ({ template: row?.template, template_title: row?.template_title, files: row?.files });

function usePageMembership(id: string, machine: Parameters<typeof useMembership>[2]) {
  const { library } = useServices();
  const listed = useSyncExternalStore(library.subscribe, () => {
    const { items, starred } = library.getState();
    return items.find((it) => it.id === id) ?? starred.find((it) => it.id === id);
  });
  const whose = useMembership(id, listed, machine);
  const failed = !!whose.error;
  const { member, count: inside, unsure } = whose;
  const count = inside ?? 1;
  const people = count > 1 ? count - 1 : 0;
  const shared = !!member || count > 1;
  const edits = member?.role === "edit";
  const viewsOnly = unsure || (!!member && member.role !== "edit");
  return { listed, whose, failed, count, people, shared, edits, viewsOnly };
}

/** Reading one artifact: header, title, who can read it, the agent's cards, then the body. */
export default function ArtifactPage({ id }: { id: string }) {
  const { source } = useServices();
  const sourceHere = useSourceHere();
  const base = useContext(PathBase);
  const { view, last, error, refresh, saved } = useArtifactView(id);
  const { listed, whose, failed, count, people, shared, edits, viewsOnly } = usePageMembership(id, view?.thread.machine);
  const { member, count: inside, answering, pending, unsure, known, filesOf, ask: askWhose, links } = whose;
  useRememberOpened(id, view?.thread.title);
  const [dialog, setDialog] = useState<DialogName | null>(null);
  const [agentAsked, setAgentAsked] = useState(false);
  const access = useArtifactAccess(id, member?.agents ? "requests" : member || pending ? "off" : "owner", agentAsked || dialog === "who");
  // A comment nobody would take: what was typed is kept, as when it is closed.
  if (dialog === "comment" && viewsOnly) setDialog(null);
  const [place, setPlace] = useOpenPlace(viewsOnly);
  useUnsentMark(id, view);
  const pictures = usePictures(viewsOnly);
  const shown = useShownPost(view, dialog !== null || place !== null || pictures.busy, saved, member?.owner);
  const { round, pick } = shown;
  const setRound = useVersionInAddress(view, round, pick);
  const heading = useRef<HTMLHeadingElement>(null);
  const column = useRef<HTMLDivElement>(null);
  const loaded = !!view;
  const { width, said, widen } = useWidth(column, loaded);
  const trace = useCanTrace(id, loaded && whose.shares && !member && !pending);
  const { show, notify, retry } = useArtifactFeedback({
    heading,
    column,
    loaded,
    view,
    refresh,
    reloadAccess: access.reload,
    askWhose,
    redraw: pictures.redraw,
    failed: !!(error || access.error || whose.error),
  });
  // Only a server that names sharing takes other artifacts with an answer, and it says who is in.
  const canAttach = inside !== undefined && (!member || edits);
  const writers = useWriters(view, { owner: member?.owner, known, answering, attachTo: canAttach ? id : undefined });

  const t = view?.thread;
  const drawing = useDrawingActions(view, round, !pending && (!member || edits), filesOf);
  const writable = !!t && !pending && (!member || edits) && isOwnArtifact(t) && t.kind === "canvas";
  useEditorAhead(writable);
  const own = !!t && !member && !pending && isOwnArtifact(t);
  const yours = !!t && isYours(t);
  const accessText = access.access && ruleLabel({ ...access.access, unpublished: t?.unpublished }, access.level, access.names, yours);
  const nothingToShare = !member && holdsOnlyQuestions(view?.posts ?? []);
  const menu = useArtifactCommands(
    {
      own,
      writable,
      received: !!member || pending,
      leave: !!member,
      heard: !!view && hasReader(view, view.posts[round], shared) && !viewsOnly,
      unpublished: t?.unpublished,
      access: accessText ? { readers: accessText, shared: count > 1 } : undefined,
      id,
      trace,
      starred: listed?.starred,
      elsewhere: !!source && !member && !pending,
      archivable: !source && !member && !pending && listed?.author !== "shared",
      archived: t?.status === "archived",
      nothingToShare,
    },
    {
      ready: loaded && !pending,
      known,
      enabled: loaded && !dialog && !place,
      column,
      widen,
      download: drawing.download,
      setDialog,
      notify,
      show,
    },
  );
  const restore = t?.status === "archived" ? menu.find((m) => m.label === S.menu.restore)?.onSelect : undefined;

  if (!view || !t || !loaded) return <ArtifactLoading id={id} member={member} error={error} retry={retry} last={last} />;

  const agent = agentLabel(t.agent);
  const by = versionBy(view.posts, view.posts[round]?.id, t, writers.who);
  const crumbs = pending
    ? [{ label: t.title, current: true }]
    : member
      ? [{ label: S.member.crumb }, { label: t.title, current: true }]
      : artifactCrumbs(t, listed?.session_id ? { id: listed.session_id, repo: listed.repo } : undefined, sourceHere);
  // Questions between are not versions, here as in the tabs.
  const { newest, shownVersion } = drawing;
  // Yours says when its text changed: unpublishing or renaming it moves updated_at too.
  const shownAt = ((shownVersion < newest || isOwnArtifact(t)) && view.posts[round]?.created_at) || t.updated_at;
  const page = (
    <div className="cz-art">
      <ArtifactHeader
        crumbs={crumbs}
        menu={menu}
        edit={drawing.edit}
        width={widen && <WidthButton width={width} said={said} onNext={widen} />}
      />
      <div className="cz-col" data-width={width === "normal" ? undefined : width} ref={column}>
        <p className="cz-where">{whereLine(crumbs)}</p>
        {/* A name that is the text's first line stands there already. */}
        <h1 tabIndex={-1} ref={heading} className={namedByItsText(view, view.posts[round]) ? "sr-only" : undefined}>
          {t.title}
        </h1>
        <div className="cz-tempo">
          {artifactMeta({ ...t, updated_at: shownAt, posts: newest, ...madeOf(listed) }, undefined, shownVersion)}
          <FilesOf.Provider value={filesOf}>
            <DrawingTools
              {...drawing.tools}
              owner={member?.owner.name}
              close={(share) => {
                drawing.close();
                refresh();
                if (share) setDialog("share");
              }}
            />
          </FilesOf.Provider>
          {!pending &&
            !member &&
            !unsure &&
            !source &&
            !view.origin &&
            shownVersion === newest &&
            t.status === "active" &&
            (t.kind === "page" || t.kind === "post") &&
            view.posts[round] && <BlockButton id={id} post={view.posts[round]} refresh={refresh} />}
          {writable && (
            <button type="button" className="cz-link" onClick={() => navigate(base + editPath(id))}>
              Edit
            </button>
          )}
        </div>
        {t.summary && <div className="cz-summary">Finished: {t.summary}</div>}
        {view.origin && <OriginLine origin={view.origin} />}
        {member && <MemberLine member={member} onOpen={() => setDialog("members")} />}
        <ClosedNoteLine id={id} />
        <KeptInNoteLine ids={[id, view.draft?.id]} newest={view.posts.at(-1)} />
        {!member && (
          <AccessLines
            readers={access.access && (yours || access.access.rule !== "follow") ? accessText : undefined}
            count={count}
            invited={invitedTo(whose.roster)}
            onReaders={() => setDialog("who")}
            onPeople={() => setDialog("people")}
          />
        )}
        {failed && dialog !== "members" && <ErrorText error={S.member.checkFailed} onRetry={() => askWhose()} />}
        {access.error ? <ErrorText error={member ? S.member.requestsFailed : access.error} onRetry={retry} /> : null}
        {t.status === "archived" && (
          <div className="cz-archived" role="note">
            {view.archived_by ? archivedLine(view.archived_by) : "Archived"}. It's hidden from the library. Find it under Library ⋯ →
            Archived.
            {restore && (
              <button type="button" className="cz-link" onClick={restore}>
                {S.menu.restore}
              </button>
            )}
          </div>
        )}
        {t.unpublished && (
          <div className="cz-unpub">
            {unpublishedLine}
            <button type="button" className="cz-link" onClick={menu.find((m) => m.hint === "u")?.onSelect}>
              Publish again
            </button>
          </div>
        )}
        <OpenInCadenza origin={source?.url} path={artifactPath(id)} place={placeQuery} />
        <RoundTabs kind={t.kind} posts={view.posts} questions={view.questions} title={t.title} round={round} onRound={setRound} />
        {by && !pending && <p className="cz-by">{by}</p>}
        <PutBack
          view={view}
          postId={view.posts[round]?.id}
          readOnly={(!!member && !edits) || pending}
          onDone={(text, postId) => {
            pick(postId);
            notify.done(text);
          }}
          onRefused={notify.changed}
        />
        {!view.origin && !pending && !failed && (
          <ArtifactMentions
            key={id}
            id={id}
            hasRoster={inside !== undefined}
            column={column}
            member={member}
            roster={whose.roster}
            names={access.names}
            onAgent={setAgentAsked}
            refresh={askWhose}
          />
        )}
        <DrawingActions.Provider value={{ ...drawing.tools.actions, pending }}>
          <FilesOf.Provider value={filesOf}>
            <Reading
              shared={shared}
              received={!!member || pending}
              viewsOnly={viewsOnly}
              view={view}
              shown={shown}
              onRound={setRound}
              access={access}
              agent={agent}
              notify={notify}
              keys={!dialog && !place}
              attempt={pictures.attempt}
              place={place}
              onPlace={setPlace}
              pictures={pictures.host(commenting(view, view.posts[round], viewsOnly, shared) === "write")}
            />
          </FilesOf.Provider>
        </DrawingActions.Provider>
      </div>
      {member && dialog === "members" && (
        <Dialog title={S.member.people} className="share-dlg share-sheet share-came" onClose={() => setDialog(null)}>
          <LoadingBoundary fallback={<p className="cz-hint">{S.app.loading}</p>}>
            <PeopleList id={id} member={member} failed={failed} onAsk={askWhose} />
          </LoadingBoundary>
          <div className="cz-send">
            <button type="button" className="btn" onClick={() => setDialog("leave")}>
              {leaveWords.action}
            </button>
          </div>
        </Dialog>
      )}
      <Suspense fallback={null}>
        {member && dialog === "leave" && <LeaveDialog id={id} title={t.title} member={member} onClose={() => setDialog(null)} />}
      </Suspense>
      <ArtifactDialogs
        open={dialog}
        onClose={() => setDialog(null)}
        onOpen={setDialog}
        thread={t}
        post={view.posts[round]}
        posts={view.posts}
        origin={view.origin}
        accessLine={accessText || undefined}
        access={access}
        people={people}
        links={links ?? 0}
        agent={agent}
        notify={notify}
      />
      {pictures.dialog({ posts: view.posts, access, agent, notify })}
    </div>
  );
  return <WritersContext.Provider value={writers}>{page}</WritersContext.Provider>;
}
