import type { Client } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";

/**
 * The page to finish before this one can be tried again. The server finds an unconfirmed page by its place and name,
 * newest first, so of two alike only the newest can be asked for.
 */
export function finishFirst(c: SentCopy, copies: readonly SentCopy[]): SentCopy | undefined {
  const alike = (x: SentCopy) =>
    x.audience === "public" && x.state === "unconfirmed" && x.host_id === c.host_id && (x.name ?? "") === (c.name ?? "");
  const newer = (a: SentCopy, b: SentCopy) => a.created_at - b.created_at || (a.id < b.id ? -1 : 1);
  if (!alike(c)) return undefined;
  const newest = copies.filter(alike).reduce((a, b) => (newer(b, a) > 0 ? b : a), c);
  return newest.id === c.id ? undefined : newest;
}

/** Said in place of Try again while `finishFirst` names another page. */
export const FINISH_FIRST =
  "A newer page with the same name on the same server isn't confirmed either. Finish or unpublish that one first.";

/**
 * Finishes a copy its source never confirmed by asking for the same one again: no second copy is made. One that
 * follows new versions starts at the latest; any other keeps the version it was shared with.
 * `as` is the @name a person's copy goes out under (NameLine.go).
 */
export async function shareAgain(client: Client, c: SentCopy, as: { as?: string } = {}): Promise<void> {
  const params = { id: c.artifact_id };
  const sync = c.sync === "auto";
  const how = { sync, version: sync ? undefined : c.version };
  // The server finds the page by its name; one that would end must not come out open for good.
  const page = { host_id: c.host_id ?? "", name: c.name || undefined, ends_at: c.ends_at || undefined };
  if (c.audience === "public") await client.call("copy-publish", { params, body: { ...page, ...how } });
  else await client.call("copy-send", { params, body: { to: c.to ?? "", host_id: c.host_id, ...how, ...as } });
}
