// The search of the library, or of the templates, in the address (/?q=plan). Its entry in the browser's history says in which sign-in of this tab
// it was written, so that after signing out Back shows nobody what was searched for.

const KEY = "cadenza.search-signin";

function signIn(): string {
  try {
    return sessionStorage.getItem(KEY) ?? "";
  } catch {
    return ""; // storage blocked
  }
}

/** The search in the address; undefined for one written before a sign-out. An address someone typed or opened counts. */
export function searchHere(): string | undefined {
  const q = new URLSearchParams(location.search).get("q") ?? "";
  const state = history.state as { search?: string } | null;
  return q && state?.search !== undefined && state.search !== signIn() ? undefined : q;
}

/** Puts the search into the address, and more of what the list shows into its entry; false when the browser takes no more changes for now (Safari throws, Chromium ignores them). */
export function putSearch(q: string, more?: { filter: number }): boolean {
  const query = new URLSearchParams(location.search);
  if (q) query.set("q", q);
  else query.delete("q");
  const want = query.toString();
  try {
    history.replaceState({ ...history.state, ...more, search: signIn() }, "", location.pathname + (want && `?${want}`));
  } catch {
    return false;
  }
  return new URLSearchParams(location.search).toString() === want;
}

/** The searches in this tab's history so far belong to who signs out now. */
export function endSearches(): void {
  try {
    sessionStorage.setItem(KEY, String(Date.now()));
  } catch {
    /* storage blocked */
  }
}

/** While nobody is signed in: takes such a search out of the address, also of one Back leads to. Returns what stops it. */
export function hideOldSearches(): () => void {
  const hide = () => {
    if (searchHere() === undefined) putSearch("");
  };
  hide();
  window.addEventListener("popstate", hide);
  return () => window.removeEventListener("popstate", hide);
}
