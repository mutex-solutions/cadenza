import { linkToken } from "@cadenza/app-state";

/**
 * A link pasted over the one a page has open changes only what follows #, and the browser loads nothing: a new link
 * loads the page anew. The page's own link again only leaves the address, so what was typed stays. Returns how to stop.
 */
export function onNewLink(own: () => string | null): () => void {
  const changed = () => {
    const token = linkToken(location.hash);
    if (token && token === own()) history.replaceState(history.state, "", location.pathname);
    else if (token) location.reload();
  };
  window.addEventListener("hashchange", changed);
  return () => window.removeEventListener("hashchange", changed);
}
