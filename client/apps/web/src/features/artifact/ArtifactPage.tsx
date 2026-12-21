import { useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import { agentLabel, artifactCrumbs, artifactMeta, holdsOnlyQuestions, isOwnArtifact, ruleLabel } from "@cadenza/app-state";
import type { KeyId } from "@cadenza/keys";
import { ApiError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { requestedAction, type ArtifactAction } from "../../app/actions.ts";
import { useKeys, type KeyHandlers } from "../../app/keys.tsx";
import { Link, navigate, PathBase, useSearch } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { OpenInCadenza } from "../links/OpenInCadenza.tsx";
import { ArtifactBody, RoundTabs } from "./ArtifactBody.tsx";
import { ArtifactDialogs } from "./ArtifactDialogs.tsx";
import { ArtifactHeader } from "./ArtifactHeader.tsx";
import { copyText } from "../../app/clipboard.ts";
import { focusRequest, inReadingPane } from "./keys.ts";
import { artifactMenu, type DialogName } from "./menuItems.ts";
import type { Notify } from "./notify.ts";
import { artifactPath, editPath } from "./paths.ts";
import { RequestCards } from "./RequestCards.tsx";
import { useArtifactAccess } from "./useArtifactAccess.ts";
import { useArtifactView } from "./useArtifactView.ts";
import { useRememberOpened } from "./useRememberOpened.ts";
import "./artifact.css";

const MENU_KEY_IDS: Record<string, KeyId> = {
  c: "comment",
  e: "edit",
  s: "share",
  w: "who-can-read",
  "*": "star",
  x: "export",
  i: "copy-id",
  r: "request",
  u: "unpublish",
  d: "delete",
};

function menuKeys(
  menu: ReturnType<typeof artifactMenu>,
  reviewOpen: boolean,
  nothingToShare: boolean,
  show: (text: string) => void,
): KeyHandlers {
  const handlers: KeyHandlers = {};
  for (const m of menu) {
    if (!m.hint || (reviewOpen && m.hint === "c")) continue;
    const id = MENU_KEY_IDS[m.hint];
    if (!id) continue;
    const select = m.onSelect;
    handlers[id] = (e) => {
      if (!inReadingPane(e.target)) return false;
      select();
    };
  }
  if (nothingToShare)
    handlers.share = (e) => {
      if (!inReadingPane(e.target)) return false;
      show(S.menu.nothingToShare);
    };
  return handlers;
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

/** Reading one artifact: header, title, who can read it, the agent's cards, then the body. */
export default function ArtifactPage({ id }: { id: string }) {
  const { client, library, toaster, source } = useServices();
  const base = useContext(PathBase);
  const { view, error, refresh } = useArtifactView(id);
  const listed = useSyncExternalStore(library.subscribe, library.getState).items.find((it) => it.id === id);
  const access = useArtifactAccess(id);
  useRememberOpened(id, view?.thread.title);
  const show = useCallback((text: string, undo?: () => void) => toaster.show(text, undo), [toaster]);
  const [dialog, setDialog] = useState<DialogName | null>(null);
  const [pickedRound, setRound] = useState<number | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const search = useSearch();
  const loaded = !!view;
  // Arriving with nothing focused (j, k, a link, Back), the title takes focus so it never disappears; a row still
  // focused in the sidebar keeps it.
  useEffect(() => {
    if (loaded && (!document.activeElement || document.activeElement === document.body)) heading.current?.focus({ preventScroll: true });
  }, [loaded]);

  const reloadAccess = access.reload;
  // Try again or back online: draw the body anew too, so its files are asked for again.
  const [attempt, setAttempt] = useState(0);
  const retry = useCallback(() => {
    refresh();
    void reloadAccess();
    setAttempt((n) => n + 1);
  }, [refresh, reloadAccess]);
  useEffect(() => {
    window.addEventListener("online", retry);
    return () => window.removeEventListener("online", retry);
  }, [retry]);
  const notify: Notify = useMemo(() => {
    const changed = () => {
      refresh();
      void reloadAccess();
    };
    const undoThen = (undo: () => Promise<void>) => () => {
      void undo().then(changed, (e: unknown) => show(e instanceof Error ? e.message : String(e)));
    };
    return {
      changed,
      done: (text, undo) => {
        show(text, undo && undoThen(undo));
        changed();
      },
    };
  }, [refresh, reloadAccess, show]);

  const t = view?.thread;
  const own = !!t && isOwnArtifact(t);
  const accessText = access.access && ruleLabel(access.access, access.level, access.names);
  const nothingToShare = holdsOnlyQuestions(view?.posts ?? []);
  const menu = artifactMenu(
    {
      own,
      kind: t?.kind,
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
        const run = (v: boolean) => library.setStar(id, v).catch(() => show("Couldn't change the star. Try again."));
        void run(on);
        show(on ? "Starred" : "Unstarred", () => run(!on));
      },
      edit: () => navigate(base + editPath(id)),
      copyId: () => void copyText(`cadenza open ${id}`).then((ok) => show(ok ? "Copied" : "Your browser didn't allow copying")),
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
            library.changed();
            notify.done(was ? S.toast.restored : S.toast.archived, async () => {
              await client.call("thread-status", status(was));
              library.changed();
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

  // An open review takes c for Ask for changes; the menu keeps the rest.
  const reviewOpen = !!view?.questions.some((q) => q.review && q.status === "open");
  const handlers = menuKeys(menu, reviewOpen, nothingToShare, show);
  const rename = menu.find((m) => m.hint === "r")?.onSelect;
  // r goes to the card where the agent asks; with none, it stays the menu's key (Rename).
  handlers.request = (e) => {
    if (!inReadingPane(e.target)) return false;
    if (focusRequest()) return;
    if (!rename) return false;
    rename();
  };
  handlers.undo = () => toaster.undo();
  useKeys(view && !dialog ? handlers : {});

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
  const crumbs = artifactCrumbs(t, listed?.session_id ? { id: listed.session_id, repo: listed.repo } : undefined);
  const round = pickedRound ?? view.posts.length - 1;
  return (
    <div className="cz-art">
      <ArtifactHeader crumbs={crumbs} menu={menu} />
      <div className="cz-col">
        <p className="cz-where">
          {crumbs
            .slice(0, -1)
            .map((c) => c.label)
            .join(" · ")}
        </p>
        <h1 tabIndex={-1} ref={heading}>
          {t.title}
        </h1>
        <div className="cz-tempo">
          {artifactMeta({ ...t, template: listed?.template, files: listed?.files })}
          {own && t.kind === "canvas" && (
            <button type="button" className="cz-link" onClick={() => navigate(base + editPath(id))}>
              Edit
            </button>
          )}
        </div>
        {t.summary && <div className="cz-summary">Finished: {t.summary}</div>}
        {view.origin && (
          <div className="cz-origin">
            From a file · <b>{view.origin.sender}</b> · read-only
          </div>
        )}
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
            Archived. It's out of the library; Library ⋯ → Archived lists it.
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
        <OpenInCadenza origin={source?.url} path={artifactPath(id)} />
        {t.kind !== "canvas" && (
          <RoundTabs posts={view.posts} questions={view.questions} title={t.title} round={round} onRound={setRound} />
        )}
        <RequestCards
          view={view}
          postId={view.posts[round]?.id}
          onShowPost={(id) => {
            const i = view.posts.findIndex((p) => p.id === id);
            if (i >= 0) setRound(i);
          }}
          access={access}
          agent={agent}
          keys={!dialog}
          notify={notify}
        />
        <ArtifactBody
          title={t.title}
          posts={view.posts}
          replies={view.replies}
          round={round}
          onRound={setRound}
          keys={!dialog}
          attempt={attempt}
        />
      </div>
      <ArtifactDialogs
        open={dialog}
        onClose={() => setDialog(null)}
        thread={t}
        post={view.posts[round]}
        posts={view.posts}
        access={access}
        agent={agent}
        notify={notify}
      />
    </div>
  );
}
