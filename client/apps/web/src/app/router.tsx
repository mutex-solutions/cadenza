import { createContext, useContext, useSyncExternalStore, type AnchorHTMLAttributes, type MouseEvent } from "react";

/** The address of an artifact. Agents, notifications and share links use it. */
export function artifactPath(id: string): string {
  return `/a/${encodeURIComponent(id)}`;
}

/** The editor on a draft of a new canvas, from its row in Yours. */
export function draftPath(id: string): string {
  return `/new/${encodeURIComponent(id)}`;
}

const listeners = new Set<() => void>();
const notify = () => {
  for (const f of listeners) f();
};

function subscribe(f: () => void) {
  listeners.add(f);
  if (listeners.size === 1) window.addEventListener("popstate", notify);
  return () => {
    listeners.delete(f);
    if (listeners.size === 0) window.removeEventListener("popstate", notify);
  };
}

/** How many screens deep this tab is in the app: what `navigate` pushed and Back hasn't undone. */
function depth(): number {
  const state: unknown = history.state;
  const at = state && typeof state === "object" && "depth" in state ? state.depth : 0;
  return typeof at === "number" ? at : 0;
}

/** True when the browser's Back stays in the app. */
export function canGoBack(): boolean {
  return depth() > 0;
}

/** Goes to an address in the app without reloading; Back and Forward work. */
export function navigate(to: string, opts: { replace?: boolean } = {}): void {
  if (to === location.pathname + location.search) return;
  if (opts.replace) history.replaceState(history.state, "", to);
  else history.pushState({ depth: depth() + 1 }, "", to);
  window.scrollTo?.(0, 0);
  notify();
}

/** The current path; re-renders on navigation. */
export function usePath(): string {
  return useSyncExternalStore(subscribe, () => location.pathname);
}

/** The current query string, e.g. "?do=share"; re-renders on navigation. */
export function useSearch(): string {
  return useSyncExternalStore(subscribe, () => location.search);
}

/**
 * The address prefix of another source's screens ("/sources/<source>"), set around
 * that source's rows and pages so their artifact links open there.
 */
export const PathBase = createContext("");

/** An <a> that navigates without reloading (unless opened in a new tab). */
export function Link({ to: path, onClick, ...rest }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) {
  const base = useContext(PathBase);
  const to = base && (path.startsWith("/a/") || path.startsWith("/new/")) ? base + path : path;
  const handle = (e: MouseEvent<HTMLAnchorElement>) => {
    onClick?.(e);
    if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    e.preventDefault();
    navigate(to);
  };
  // eslint-disable-next-line jsx-a11y/anchor-has-content -- the children come in through rest
  return <a href={to} onClick={handle} {...rest} />;
}
