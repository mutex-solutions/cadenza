// The keys of the refresh tokens a browser keeps for other servers, and forgetting them. Apart from sourceTokens.ts, for
// the web app forgets them before it has loaded what uses them.

/** Where the refresh tokens are kept: localStorage on the web, a Map in tests. */
export interface TokenShelf {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
  removeItem(key: string): void;
}

export const TOKEN_PREFIX = "cadenza.source-token.";
/** A random id of each sign-in, which its refreshes keep: tabs share it, and requests belong to one. */
export const SIGN_IN_PREFIX = "cadenza.source-sign-in.";

/** The sources a token is kept for, when the shelf can list its keys. */
export function keptTokens(shelf: TokenShelf & { length?: number; key?: (i: number) => string | null }): string[] {
  const ids: string[] = [];
  try {
    for (let i = 0; i < (shelf.length ?? 0); i++) {
      const k = shelf.key?.(i);
      if (k?.startsWith(TOKEN_PREFIX)) ids.push(k.slice(TOKEN_PREFIX.length));
    }
  } catch {
    /* storage blocked: nothing kept */
  }
  return ids;
}

export function dropToken(shelf: TokenShelf, id: string): void {
  try {
    shelf.removeItem(TOKEN_PREFIX + id);
    shelf.removeItem(SIGN_IN_PREFIX + id);
  } catch {
    /* storage blocked: nothing kept */
  }
}
