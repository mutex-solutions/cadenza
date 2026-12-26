import { useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  agentLabel,
  archivedLine,
  artifactCrumbs,
  artifactMeta,
  holdsOnlyQuestions,
  isOwnArtifact,
  commenting,
  hasReader,
  noAnswerText,
  ruleLabel,
  versionBy,
  versionOnScreen,
} from "@cadenza/app-state";
import type { KeyId } from "@cadenza/keys";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { requestedAction, type ArtifactAction } from "../../app/actions.ts";
import { useKeys, type KeyHandlers } from "../../app/keys.tsx";
import { Link, navigate, PathBase, useSearch } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { useSourceHere } from "../sources/useSources.ts";
import { OpenInCadenza } from "../links/OpenInCadenza.tsx";
import { RoundTabs } from "./ArtifactBody.tsx";
import { ArtifactDialogs } from "./ArtifactDialogs.tsx";
import { ArtifactHeader } from "./ArtifactHeader.tsx";
import { copyText } from "../../app/clipboard.ts";
import { focusAnswers, focusRequest, inReadingPane, pickAnswer, pressRequest } from "./keys.ts";
import type { OpenPlace } from "./comments/useBlockComments.tsx";
import { artifactMenu, type DialogName } from "./menuItems.ts";
import type { Notify } from "./notify.ts";
import { OriginLine } from "./OriginLine.tsx";
import { placeQuery } from "./post/pagesHost.ts";
import { pressPageButton } from "./keys.ts";
import { artifactPath, editPath } from "./paths.ts";
import { PutBack } from "./PutBack.tsx";
import { Reading } from "./Reading.tsx";
import { jumpSection } from "./sections.ts";
import { useUnsentMark } from "./useArchiveMarks.ts";
import { useArtifactAccess } from "./useArtifactAccess.ts";
import { useArtifactView } from "./useArtifactView.ts";
import { useKeepFocus } from "./useKeepFocus.ts";
import { usePictures } from "./usePictures.tsx";
import { useRememberOpened } from "./useRememberOpened.ts";
import { useShownPost } from "./useShownPost.ts";
import { useRetryWhenBack } from "./useRetryWhenBack.ts";
import { useVersionInAddress } from "./useVersionInAddress.ts";
import { useWidth } from "./width.ts";
import { WidthButton } from "./WidthButton.tsx";
import "./artifact.css";

// The menu's letters that are also keys of the page; the rest (p, u) only work with the menu open.
const MENU_KEY_IDS: Record<string, KeyId> = {
  c: "comment",
  e: "edit",
  s: "star",
  S: "share",
  y: "copy-link",
  w: "who-can-read",
  x: "export",
  i: "copy-id",
  r: "request",
  d: "delete",
};

/** A key of the reading pane: with focus in the sidebar or a list, the key stays theirs. */
function inPane(run: (e: KeyboardEvent) => boolean | void): (e: KeyboardEvent) => boolean | void {
  return (e) => (inReadingPane(e.target) ? run(e) : false);
}

function menuKeys(menu: ReturnType<typeof artifactMenu>, nothingToShare: boolean, show: (text: string) => void): KeyHandlers {
  const handlers: KeyHandlers = {};
  for (const m of menu) {
    const id = m.hint && MENU_KEY_IDS[m.hint];
    if (id) handlers[id] = inPane(m.onSelect);
  }
  if (nothingToShare) handlers.share = inPane(() => show(S.menu.nothingToShare));
  return handlers;
}

/**
 * The keys of the cards where an agent asks: a approves or allows (or goes to the answers), n says no, c asks for
 * changes, 1 to 9 pick an answer, r goes from one card to the next. With no card, c and r stay the menu's.
 */
function requestKeys(menu: KeyHandlers): KeyHandlers {
  const or = (first: () => boolean, then?: KeyHandlers[KeyId]) => inPane((e) => (first() ? undefined : then ? then(e) : false));
  return {
    approve: or(() => pressRequest("a") || focusAnswers()),
    deny: or(() => pressRequest("n")),
    comment: or(() => pressRequest("c"), menu.comment),
    pick: inPane((e) => (pickAnswer(Number(e.key)) ? undefined : false)),
    queue: or(() => pressRequest("q")),
    request: or(() => focusRequest(), menu.comment ?? menu.request),
  };
}

const DIALOG_FOR_ACTION: Record<ArtifactAction, DialogName> = {
  share: "share",
  access: "who",
  rename: "rename",
  delete: "delete",
};

/** Takes the action a link asked for out of the address, so a reload doesn't ask again. */
function forgetAction(search: string) {
  const rest = new URLSearchParams(search);
  rest.delete("do");
  const qs = rest.toString();
  navigate(location.pathname + (qs ? `?${qs}` : ""), { replace: true });
}

/** The path without the title, in one line for narrow screens: "Home · vm0 · shop-web". */
function whereLine(crumbs: ReturnType<typeof artifactCrumbs>): string {
  return crumbs
    .slice(0, -1)
    .map((c) => c.label)
    .join(" · ");
}

/** Reading one artifact: header, title, who can read it, the agent's cards, then the body. */
export default function ArtifactPage({ id }: { id: string }) {
  const { client, library, toaster, source } = useServices();
  const sourceHere = useSourceHere();
  const base = useContext(PathBase);
  const { view, error, refresh, saved } = useArtifactView(id);
  const { items, starred } = useSyncExternalStore(library.subscribe, library.getState);
  const listed = [...items, ...starred].find((it) => it.id === id);
  const access = useArtifactAccess(id);
  useRememberOpened(id, view?.thread.title);
  const show = useCallback((text: string, undo?: (keyboard?: boolean) => void, ms?: number) => toaster.show(text, undo, ms), [toaster]);
  const [dialog, setDialog] = useState<DialogName | null>(null);
  // The part whose comments are open.
  const [place, setPlace] = useState<OpenPlace | null>(null);
  useUnsentMark(id, view);
  const pictures = usePictures();
  const shown = useShownPost(view, dialog !== null || place !== null || pictures.busy, saved);
  const { round, pick } = shown;
  const setRound = useVersionInAddress(view, round, pick);
  const heading = useRef<HTMLHeadingElement>(null);
  const column = useRef<HTMLDivElement>(null);
  const loaded = !!view;
  const { width, said, widen } = useWidth(column, loaded);
  const search = useSearch();
  // Arriving with nothing focused (j, k, a link, Back), the title takes focus so it never disappears; a row still
  // focused in the sidebar keeps it.
  useEffect(() => {
    if (loaded && (!document.activeElement || document.activeElement === document.body)) heading.current?.focus({ preventScroll: true });
  }, [loaded]);
  useKeepFocus(column, heading, loaded);

  const reloadAccess = access.reload;
  const { redraw } = pictures;
  // Try again or back online: draw the body anew too, so its files are asked for again.
  const retry = useCallback(() => {
    refresh();
    void reloadAccess();
    redraw();
  }, [refresh, reloadAccess, redraw]);
  useRetryWhenBack(!!(error || access.error), retry);
  const notify: Notify = useMemo(() => {
    const changed = () => {
      refresh();
      void reloadAccess();
    };
    const undoThen = (undo: () => Promise<void>) => (keyboard?: boolean) => {
      const at = document.activeElement;
      // Only focus that is lost, on the title or on the message itself moves: a row in the sidebar keeps it.
      if (keyboard && (!at || at === document.body || at === heading.current || at.closest(".toast"))) {
        heading.current?.focus({ preventScroll: true });
        heading.current?.scrollIntoView({ block: "center" });
      }
      void undo().then(changed, (e: unknown) => show(e instanceof Error ? e.message : String(e)));
    };
    return {
      changed,
      done: (text, undo, ms) => {
        show(text, undo && undoThen(undo), ms);
        changed();
      },
    };
  }, [refresh, reloadAccess, show]);

  const t = view?.thread;
  const own = !!t && isOwnArtifact(t);
  const accessText = access.access && ruleLabel(access.access, access.level, access.names, own);
  const nothingToShare = holdsOnlyQuestions(view?.posts ?? []);
  const menu = artifactMenu(
    {
      own,
      kind: t?.kind,
      heard: !!view && hasReader(view, view.posts[round]),
      unpublished: t?.unpublished,
      access: accessText,
      id,
      starred: listed?.starred,
      elsewhere: !!source,
      archivable: !source && listed?.author !== "shared",
      archived: t?.status === "archived",
      nothingToShare,
    },
    {
      open: setDialog,
      toggleStar: () => {
        const on = !listed?.starred;
        const run = (v: boolean) => library.setStar(id, v).catch((e: unknown) => show(noAnswerText(e) ?? S.toast.starFailed));
        void run(on);
        show(on ? "Starred" : "Unstarred", () => run(!on));
      },
      edit: () => navigate(base + editPath(id)),
      copyId: () => void copyText(`cadenza open ${id}`).then((ok) => show(ok ? S.toast.copied : S.toast.copyBlocked)),
      copyLink: () => {
        const link = (source?.url ?? location.origin) + artifactPath(id) + placeQuery();
        void copyText(link).then((ok) => show(ok ? S.toast.linkCopied : S.toast.copyBlocked));
      },
      togglePublished: () => {
        const op = t?.unpublished ? "artifact-publish" : "artifact-unpublish";
        const back = t?.unpublished ? "artifact-unpublish" : "artifact-publish";
        void client.call(op, { params: { id } }).then(
          () => notify.done(t?.unpublished ? "Published again" : "Unpublished", () => client.call(back, { params: { id } })),
          (e: unknown) => show(e instanceof Error ? e.message : String(e)),
        );
      },
      toggleArchived: () => {
        const status = (archived: boolean) => ({ params: { id }, body: { status: archived ? "archived" : "active" } });
        const was = t?.status === "archived";
        void client.call("thread-status", status(!was)).then(
          () => {
            library.archived(id, !was);
            notify.done(was ? S.toast.restored : S.toast.archived, async () => {
              await client.call("thread-status", status(was));
              library.archived(id, was);
            });
          },
          (e: unknown) => show(e instanceof Error ? e.message : String(e)),
        );
      },
    },
  );
  const restore = t?.status === "archived" ? menu.find((m) => m.label === S.menu.restore)?.onSelect : undefined;
  useEffect(() => {
    if (!view || !t) return;
    const action = requestedAction(search);
    if (!action) return;
    forgetAction(search);
    // A library row can ask for Share before it knows the artifact only holds a question.
    if (action === "share" && nothingToShare) show(S.menu.nothingToShare);
    else setDialog(DIALOG_FOR_ACTION[action]);
  }, [view, t, search, nothingToShare, show]);

  const fromMenu = menuKeys(menu, nothingToShare, show);
  const handlers: KeyHandlers = {
    ...fromMenu,
    ...requestKeys(fromMenu),
    "section-next": inPane(() => jumpSection(column.current, 1)),
    "section-prev": inPane(() => jumpSection(column.current, -1)),
    // v goes to the version tabs, where ← → change the version.
    versions: inPane(() => {
      const tab = column.current?.querySelector<HTMLElement>(".cz-rounds [aria-selected='true']");
      if (tab) tab.focus();
      else show(S.keys.oneVersion);
    }),
    ...(widen && { width: inPane(widen) }),
    "page-next": inPane(() => pressPageButton("Next page")),
    "page-prev": inPane(() => pressPageButton("Previous page")),
    contents: inPane(() => pressPageButton("Contents")),
    undo: (event) => toaster.undo(!!event.key),
  };
  useKeys(view && !dialog && !place ? handlers : {});

  if (!view || !t) {
    return error ? (
      <div className="cz-col">
        {error instanceof ApiError && error.kind === "not_found" ? (
          <div className="cz-gone" role="alert">
            <b>That artifact isn't here (any more)</b>
            <span>It was deleted, or it isn't shared with you.</span>
          </div>
        ) : (
          <ErrorText error={error} onRetry={retry} />
        )}
        <Link to="/" className="btn cz-gone-back">
          Back to the library
        </Link>
      </div>
    ) : (
      <p className="cz-muted cz-col">Loading…</p>
    );
  }

  const agent = agentLabel(t.agent);
  const by = versionBy(view.posts, view.posts[round]?.id, t);
  const crumbs = artifactCrumbs(t, listed?.session_id ? { id: listed.session_id, repo: listed.repo } : undefined, sourceHere);
  // Questions between are not versions, here as in the tabs.
  const newest = Math.max(1, versionOnScreen(view.posts));
  const shownVersion = Math.max(1, versionOnScreen(view.posts, view.posts[round]?.id));
  const shownAt = (shownVersion < newest && view.posts[round]?.created_at) || t.updated_at;
  return (
    <div className="cz-art">
      <ArtifactHeader crumbs={crumbs} menu={menu} width={widen && <WidthButton width={width} said={said} onNext={widen} />} />
      <div className="cz-col" data-width={width === "normal" ? undefined : width} ref={column}>
        <p className="cz-where">{whereLine(crumbs)}</p>
        <h1 tabIndex={-1} ref={heading}>
          {t.title}
        </h1>
        <div className="cz-tempo">
          {artifactMeta(
            { ...t, updated_at: shownAt, posts: newest, template: listed?.template, files: listed?.files },
            undefined,
            shownVersion,
          )}
          {own && t.kind === "canvas" && (
            <button type="button" className="cz-link" onClick={() => navigate(base + editPath(id))}>
              Edit
            </button>
          )}
        </div>
        {t.summary && <div className="cz-summary">Finished: {t.summary}</div>}
        {view.origin && <OriginLine origin={view.origin} />}
        {access.access && (own || access.access.rule !== "follow") && (
          <button type="button" className="cz-access-line" onClick={() => setDialog("who")}>
            <Icon name="lock" size={16} />
            <span>
              Readable by <b>{accessText}</b>
            </span>
            <Icon name="chev" size={16} />
          </button>
        )}
        {access.error ? <ErrorText error={access.error} onRetry={retry} /> : null}
        {t.status === "archived" && (
          <div className="cz-archived" role="note">
            {view.archived_by ? archivedLine(view.archived_by) : "Archived"}. It's out of the library; Library ⋯ → Archived lists it.
            {restore && (
              <button type="button" className="cz-link" onClick={restore}>
                {S.menu.restore}
              </button>
            )}
          </div>
        )}
        {t.unpublished && (
          <div className="cz-unpub">
            Unpublished. Agents you allowed see nothing until you publish again.
            <button type="button" className="cz-link" onClick={menu.find((m) => m.hint === "u")?.onSelect}>
              Publish again
            </button>
          </div>
        )}
        <OpenInCadenza origin={source?.url} path={artifactPath(id)} place={placeQuery} />
        <RoundTabs posts={view.posts} questions={view.questions} title={t.title} round={round} onRound={setRound} />
        {by && <p className="cz-by">{by}</p>}
        <PutBack
          view={view}
          postId={view.posts[round]?.id}
          onDone={(text, postId) => {
            pick(postId);
            notify.done(text);
          }}
          onRefused={notify.changed}
        />
        <Reading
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
          pictures={pictures.host(commenting(view, view.posts[round]) === "write")}
        />
      </div>
      <ArtifactDialogs
        open={dialog}
        onClose={() => setDialog(null)}
        thread={t}
        post={view.posts[round]}
        posts={view.posts}
        origin={view.origin}
        access={access}
        agent={agent}
        notify={notify}
      />
      {pictures.dialog({ posts: view.posts, access, agent, notify })}
    </div>
  );
}
