import { createContext, useContext, useSyncExternalStore, type AnchorHTMLAttributes, type MouseEvent } from "react";
import { isKeysPath, onKeysPage } from "./keysPage.ts";
import { askLeaving as ask, heldBack, type MayLeave } from "@cadenza/app-state";

/** The address of an artifact. Agents, notifications and share links use it. */
export function artifactPath(id: string): string {
  return `/a/${encodeURIComponent(id)}`;
}

/** An artifact's address from a search that found its words in one version, which the page then shows. */
export function foundPath(id: string, post: string | undefined): string {
  return post ? `${artifactPath(id)}?post=${encodeURIComponent(post)}` : artifactPath(id);
}

/** The editor on a draft of a new canvas, from its row in Yours. */
export function draftPath(id: string): string {
  return `/new/${encodeURIComponent(id)}`;
}

const listeners = new Set<() => void>();
/** The address was renamed under the screen that is open: it stays the screen it was until the next move. */
let renamed: { to: string; shown: string } | undefined;
let visits = 0;
/** Goes up with each move through the browser's history; arrived is that number while such a move was the last one. */
let steps = 0;
let arrived = 0;
/** Goes up when somebody leaves a screen, not when its address is only written another way. */
let moves = 0;
/** The path and depth this tab was at last: a move through the history is heard of only once the address has changed. */
let last = { path: "", search: "", depth: 0 };
const here = () => ({ path: location.pathname, search: location.search, depth: depth() });
/** The browser went elsewhere and is brought back: until then the screen stays as it was. */
let returning = false;
/** The next move through the history was let go already. */
let passing = false;
const shownPath = () => {
  const path = returning ? last.path : location.pathname;
  return renamed?.to === path ? renamed.shown : path;
};
const notify = () => {
  last = here();
  if (renamed && renamed.to !== location.pathname) {
    // At the address the screen had before, e.g. New note once more: a new visit, not that screen.
    if (renamed.shown === location.pathname) visits++;
    renamed = undefined;
  }
  for (const f of listeners) f();
};

/** Asks f before this screen goes, by a link, a key or the browser's Back. Returns what ends it. */
export function askLeaving(f: MayLeave): () => void {
  last = here();
  return ask(f);
}

/** The browser is elsewhere already: back to the page that is held, and there again when it is let go. */
function heldStep(): boolean {
  const by = depth() - last.depth;
  const to = location.pathname + location.search;
  // The same number of screens deep, e.g. at an address the app didn't open: the way back isn't known.
  const go = by
    ? () => {
        passing = true;
        history.go(by);
      }
    : () => move(to);
  if (location.pathname === last.path || !heldBack(go)) return false;
  if (by) {
    returning = true;
    history.go(-by);
  } else history.pushState({ depth: last.depth }, "", last.path + last.search);
  return true;
}

const stepped = () => {
  if (returning) {
    returning = false;
    return;
  }
  if (!passing && heldStep()) return;
  passing = false;
  arrived = ++steps;
  // A link to a place on this screen, such as Skip to content, leaves nothing.
  if (location.pathname !== last.path || location.search !== last.search) moves++;
  notify();
};

export function subscribe(f: () => void) {
  listeners.add(f);
  if (listeners.size === 1) {
    last = here();
    window.addEventListener("popstate", stepped);
  }
  return () => {
    listeners.delete(f);
    if (listeners.size === 0) window.removeEventListener("popstate", stepped);
  };
}

/** How many screens deep this tab is in the app: what `navigate` pushed and Back hasn't undone. */
function depth(): number {
  const state: unknown = history.state;
  const at = state && typeof state === "object" && "depth" in state ? state.depth : 0;
  return typeof at === "number" ? at : 0;
}

/** The path of the screen `navigate` left to come here, when Back leads to it. */
export function cameFromPath(): string | undefined {
  const state: unknown = history.state;
  const from = state && typeof state === "object" && "from" in state ? state.from : undefined;
  return typeof from === "string" ? from : undefined;
}

/**
 * Goes to a screen as the app's own back arrow does: when it is the one you came from, the browser's Back, which
 * returns to the place you left (its scroll position and search), and otherwise a plain move.
 */
export function navigateBack(to: string): void {
  if (cameFromPath() === to) history.back();
  else navigate(to);
}

/** True when the browser's Back stays in the app. */
export function canGoBack(): boolean {
  return depth() > 0;
}

let leaving: (() => void) | undefined;

/** Does something just before `navigate` leaves this address, while it still is the current one. Returns what takes it back. */
export function beforeLeaving(f: () => void): () => void {
  leaving = f;
  return () => {
    if (leaving === f) leaving = undefined;
  };
}

/** Goes to an address in the app without reloading; Back and Forward work. */
export function navigate(to: string, opts: { replace?: boolean } = {}): void {
  if (to === location.pathname + location.search) return;
  const go = () => move(to, opts);
  if (new URL(to, location.href).pathname === location.pathname || !heldBack(go)) go();
}

function move(to: string, opts: { replace?: boolean } = {}): void {
  leaving?.();
  // A page for keys has nothing in it that another screen loaded, and no other screen has its policy.
  if (isKeysPath(new URL(to, location.href).pathname) !== onKeysPage()) return opts.replace ? location.replace(to) : location.assign(to);
  arrived = 0;
  if (opts.replace) history.replaceState(history.state, "", to);
  else {
    moves++;
    history.pushState({ depth: depth() + 1, from: location.pathname }, "", to);
  }
  window.scrollTo?.(0, 0);
  notify();
}

/** Gives the open screen another address, which a reload opens, without drawing the screen anew. */
export function renameHere(to: string): void {
  renamed = { to, shown: shownPath() };
  history.replaceState(history.state, "", to);
  last = here();
}

/** Another number once somebody has gone to another screen. */
export const movesMade = (): number => moves;

/** The current path; re-renders on navigation. */
export function usePath(): string {
  return useSyncExternalStore(subscribe, shownPath);
}

/** Changes when a screen that was renamed is opened again under the path it had: part of its key. */
export function useVisit(): number {
  return useSyncExternalStore(subscribe, () => visits);
}

/** The current query string, e.g. "?do=share"; re-renders on navigation. */
export function useSearch(): string {
  return useSyncExternalStore(subscribe, () => (returning ? last.search : location.search));
}

/** Which of the browser's own Back or Forward led here, each another number; 0 when a link or a press did. */
export function useStep(): number {
  return useSyncExternalStore(subscribe, () => arrived);
}

/**
 * The address prefix of another source's screens ("/sources/<source>"), set around
 * that source's rows and pages so their artifact links open there.
 */
export const PathBase = createContext("");

/** An <a> that navigates without reloading (unless opened in a new tab). */
export function Link({
  to: path,
  back,
  onClick,
  ...rest
}: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string; /** A back arrow: see navigateBack. */ back?: boolean }) {
  const base = useContext(PathBase);
  const to = base && (path.startsWith("/a/") || path.startsWith("/new/")) ? base + path : path;
  const handle = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    if (back) navigateBack(to);
    else navigate(to);
  };
  // eslint-disable-next-line jsx-a11y/anchor-has-content -- the children come in through rest
  return <a href={to} onClick={handle} {...rest} />;
}
