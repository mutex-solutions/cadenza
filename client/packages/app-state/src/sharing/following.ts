// Copies that show new versions without you: said before an agent is allowed to edit.
import type { Client } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";

const CLOSED = new Set(["removed", "taken_down"]);

/**
 * One line for public pages and one for copies you sent, when any updates by itself.
 * @internal Exported for its tests.
 */
export function followingLines(copies: readonly Pick<SentCopy, "audience" | "sync" | "state">[]): string[] {
  const live = copies.filter((c) => c.sync === "auto" && !CLOSED.has(c.state));
  const links = live.filter((c) => c.audience === "public").length;
  const sent = live.length - links;
  return [
    links === 1 && "This has a public page that updates automatically.",
    links > 1 && `This has ${links} public pages that update automatically.`,
    sent === 1 && "A copy you sent updates automatically.",
    sent > 1 && `${sent} copies you sent update automatically.`,
  ].filter((l): l is string => !!l);
}

/** The same lines for one artifact, asked of its server. When it can't say, that is said: never nothing. */
export async function loadFollowing(client: Pick<Client, "call">, id: string): Promise<string[]> {
  try {
    return followingLines((await client.call("artifact-copies", { params: { id } })).copies);
  } catch {
    return ["Couldn't check whether a copy of this updates automatically."];
  }
}
