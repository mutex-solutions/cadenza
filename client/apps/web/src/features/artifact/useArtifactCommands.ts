// A single set of commands for the artifact menu, links and keys.
import { errorLine } from "@cadenza/app-transport";
import { useContext, useEffect, type RefObject } from "react";
import { noAnswerText, setPublished } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { KeyId } from "@cadenza/keys";
import { requestedAction, type ArtifactAction } from "../../app/actions.ts";
import { copyText } from "../../app/clipboard.ts";
import { useAwaitedKeys, useKeys, type KeyHandlers } from "../../app/keys.tsx";
import { navigate, PathBase, useSearch } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { focusAnswers, focusRequest, inReadingPane, pickAnswer, pressRequest, pressPageButton } from "./keys.ts";
import { artifactMenu, type DialogName, type MenuState, type MenuActions } from "./menuItems.ts";
import type { Notify } from "./notify.ts";
import { artifactPath, editPath } from "./paths.ts";
import { placeQuery } from "./post/pagesHost.ts";
import { jumpSection } from "./sections.ts";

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

/**
 * What the page takes only once it knows whose the artifact is. Not a, n and q: they answer at once, and the card they
 * would answer may not have been on the page when the key was pressed.
 */
const KNOWN_LATER: readonly KeyId[] = [
  "comment",
  "edit",
  "share",
  "who-can-read",
  "export",
  "copy-id",
  "request",
  "delete",
  "pick",
  "question-next",
  "question-prev",
];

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
 * A key held down counts once: its repeats would answer the cards that come up after the first.
 */
function requestKeys(menu: KeyHandlers): KeyHandlers {
  const or = (first: () => boolean, then?: KeyHandlers[KeyId]) => inPane((e) => (e.repeat || first() ? undefined : then ? then(e) : false));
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
  leave: "leave",
};

/** Takes the action a link asked for out of the address, so a reload doesn't ask again. */
function forgetAction(search: string) {
  const rest = new URLSearchParams(search);
  rest.delete("do");
  const qs = rest.toString();
  navigate(location.pathname + (qs ? `?${qs}` : ""), { replace: true });
}

interface Commands {
  ready: boolean;
  known: boolean;
  enabled: boolean;
  column: RefObject<HTMLElement | null>;
  widen?: () => void;
  download?: () => void;
  setDialog: MenuActions["open"];
  notify: Notify;
  show: (text: string, undo?: (keyboard?: boolean) => void, ms?: number) => void;
}

function useMenuActions(state: MenuState, { setDialog, show, notify, download }: Commands): MenuActions {
  const { client, library, source } = useServices();
  const base = useContext(PathBase);
  const { id } = state;
  return {
    open: setDialog,
    download,
    toggleStar: () => {
      const on = !state.starred;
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
      void setPublished(client, id, !!state.unpublished).then(
        (said) => notify.done(said.text, said.undo, said.ms),
        (e: unknown) => {
          show(errorLine(e));
          notify.changed(); // agents are out also when a page could not be closed
        },
      );
    },
    toggleArchived: () => {
      const status = (archived: boolean) => ({ params: { id }, body: { status: archived ? "archived" : "active" } });
      const was = !!state.archived;
      void client.call("thread-status", status(!was)).then(
        () => {
          library.archived(id, !was);
          notify.done(was ? S.toast.restored : S.toast.archived, async () => {
            await client.call("thread-status", status(was));
            library.archived(id, was);
          });
        },
        (e: unknown) => show(errorLine(e)),
      );
    },
  };
}

export function useArtifactCommands(state: MenuState, commands: Commands) {
  const { toaster } = useServices();
  const { ready, known, enabled, column, widen, setDialog, show } = commands;
  const { nothingToShare = false, received = false } = state;
  const search = useSearch();
  const menu = artifactMenu(state, useMenuActions(state, commands));
  useEffect(() => {
    if (!ready) return;
    const action = requestedAction(search);
    if (!action || (action === "leave" && !known)) return;
    forgetAction(search);
    // An old link can ask for what only the owner does, or to leave your own.
    if (received !== (action === "leave")) return;
    // A library row can ask for Share before it knows the artifact only holds a question.
    if (action === "share" && nothingToShare) show(S.menu.nothingToShare);
    else setDialog(DIALOG_FOR_ACTION[action]);
  }, [ready, search, nothingToShare, show, received, known, setDialog]);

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
  useKeys(enabled ? handlers : {});
  useAwaitedKeys(ready ? undefined : KNOWN_LATER);
  return menu;
}
