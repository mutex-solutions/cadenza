// Attaching notes and uploads to an answer or a comment: every agent on the computer of the agent that gets it may then
// read them. In somebody else's artifact only that owner's can be attached, as far as you can open them.
import type { Client } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { isOriginal, nameOf, type Owner } from "../sharing/theirRow.ts";
import { isOwnArtifact } from "./heading.ts";

/** As many as one answer or comment can have (the server's limit). */
export const MAX_ARTIFACTS = 10;

export interface KeptArtifact {
  id: string;
  title: string;
}

interface WithArtifacts {
  readonly artifacts?: string | null;
}

const titleOf = (a: KeptArtifact): string => a.title || "Untitled";

export const attachArtifactWords = {
  action: "Attach an artifact",
  or: "or",
  artifact: "an artifact",
  /** Over the list to pick from. */
  from: (owner?: Owner): string => (owner ? `Notes and uploads of ${nameOf(owner)} that you can open` : "Your notes and uploads"),
  none: (owner?: Owner): string =>
    owner ? `${nameOf(owner)} has no other note or upload that you can open.` : "You have no other note or upload.",
  remove: (title: string): string => `Remove ${title || "Untitled"}`,
  /** Said before the person sends. */
  reads: (artifacts: readonly KeptArtifact[], computer = "the receiving agent's computer", name = false): string => {
    const one = name && artifacts[0] ? titleOf(artifacts[0]) : "this artifact";
    const what = artifacts.length > 1 ? `these ${artifacts.length} artifacts` : one;
    return `Every agent on ${computer} can read ${what} from now on.`;
  },
  count: (n: number) => `${n} artifact${n === 1 ? "" : "s"}`,
  computer: (agent = "the receiving agent") => `${agent}'s computer`,
  tooMany: `${MAX_ARTIFACTS} artifacts is the most.`,
  /** The queue doesn't carry them. */
  notTogether: "An artifact can't go with the queue. Remove it to go on.",
  notQueued: "An answer with an artifact can't wait in the queue. Send it, or remove the artifact.",
} as const;

/** Reads the artifacts kept with some words; none when there are none. */
export function keptArtifacts({ artifacts }: WithArtifacts): KeptArtifact[] {
  try {
    const list: unknown = JSON.parse(artifacts || "[]");
    if (!Array.isArray(list)) return [];
    return list.filter((a): a is KeptArtifact => typeof a?.id === "string" && typeof a.title === "string");
  } catch {
    return [];
  }
}

/** The artifacts as they are kept; without any, nothing is. */
export function artifactsText(list: readonly KeptArtifact[]): string | undefined {
  return list.length ? JSON.stringify(list.map(({ id, title }) => ({ id, title }))) : undefined;
}

/** What is sent for them, beside the words. */
export function artifactsBody(words: WithArtifacts): { artifacts?: string[] } {
  const ids = keptArtifacts(words).map((a) => a.id);
  return ids.length ? { artifacts: ids } : {};
}

/** What can be attached in the artifact `to`, newest first. owner: whose that is, when it isn't yours. */
export async function attachable(
  client: Pick<Client, "call">,
  to: string,
  q: string,
  owner?: Owner,
): Promise<Pick<LibraryItem, "id" | "title" | "kind">[]> {
  const query = {
    limit: 100,
    who: owner ? "shared" : "yours",
    ...(q.trim() ? { q: q.trim() } : {}),
    ...(owner ? { originals: true } : {}),
  };
  const theirs = (it: LibraryItem) =>
    owner ? isOriginal(it) && !!owner.handle && it.from.handle === owner.handle : !isOriginal(it) && it.author !== "shared";
  // Shared results can fill a page with other owners' artifacts. Search past empty pages before saying there are none.
  let cursor: string | undefined;
  for (;;) {
    const page = await client.call("library", { query: { ...query, cursor } });
    const found = page.items.filter((it) => it.id !== to && isOwnArtifact(it) && !it.unpublished && theirs(it));
    if (found.length || !page.next || page.next === cursor) return found.map(({ id, title, kind }) => ({ id, title, kind }));
    cursor = page.next;
  }
}
