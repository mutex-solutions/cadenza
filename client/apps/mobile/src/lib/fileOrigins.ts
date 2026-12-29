// Where each server keeps its files when that is not the server itself (object storage), learned from the links it
// gives, so the page that draws an artifact lets pictures and video load from there and nowhere else.

const NONE: readonly string[] = [];
/** Addresses kept for one server: its storage, and room for a move. */
const MAX = 3;
const known = new Map<string, readonly string[]>();

/** The other addresses this server's files were at, since the app started; the same array until there is a new one. */
export function fileOrigins(serverUrl: string): readonly string[] {
  return known.get(new URL(serverUrl).origin) ?? NONE;
}

/**
 * Notes where a file's link points. A storage without https counts only for a server that is reached without it too, as on
 * a home network: the page of one with https loads nothing from there.
 */
export function sawFileLink(serverUrl: string, link: string): void {
  if (!(/^http:/i.test(serverUrl) ? /^https?:\/\//i : /^https:\/\//i).test(link)) return;
  const server = new URL(serverUrl).origin;
  const { origin } = new URL(link);
  const had = fileOrigins(serverUrl);
  if (origin !== server && !had.includes(origin) && had.length < MAX) known.set(server, [...had, origin]);
}
