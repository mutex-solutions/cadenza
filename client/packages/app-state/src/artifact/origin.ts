// Where an artifact opened from a .cadenza file came from, and what became of the original of a copy saved from
// another source.
import { ApiError, type Client } from "@cadenza/app-transport";
import type { FileOrigin, OpenFileOutput } from "@cadenza/app-transport/api";
import { isDecisionPost } from "./versions.ts";

/** What became of a copy's original; "unknown" when its source didn't say. */
export type Original = { is: "unknown" } | { is: "same" } | { is: "newer"; version: number } | { is: "gone" };

/** True for a copy saved from another source: its original can be asked after. */
export function isSavedCopy(o: FileOrigin): o is FileOrigin & { source: string; artifact_id: string } {
  return !!o.source && !!o.artifact_id;
}

/**
 * Asks the original's source about it. client must be that source's own: the copy's source never gets to choose where
 * another one's sign-in goes.
 * @internal Exported for its tests.
 */
export async function checkOriginal(client: Pick<Client, "call">, id: string, version: number): Promise<Original> {
  try {
    const { posts } = await client.call("thread-view", { params: { id } });
    const latest = Math.max(0, ...posts.filter((p) => !isDecisionPost(p)).map((p) => p.seq));
    return latest > version ? { is: "newer", version: latest } : { is: "same" };
  } catch (e) {
    return { is: e instanceof ApiError && e.kind === "not_found" ? "gone" : "unknown" };
  }
}

/**
 * Tells set what became of the original, once its source answered, and starts over as unknown. Without a client (its
 * source is signed out, or not in the list) nobody is asked. Returns how to stop listening.
 */
export function watchOriginal(
  client: Pick<Client, "call"> | undefined,
  id: string,
  version: number,
  set: (o: Original) => void,
): () => void {
  let live = true;
  set({ is: "unknown" });
  if (client) void checkOriginal(client, id, version).then((o) => live && set(o));
  return () => {
    live = false;
  };
}

/** "Copy from Mutex · v3, original now v5", or "… · original no longer available". */
export function copyLine(o: Pick<FileOrigin, "version">, source: string, original: Original): string {
  const line = `Copy from ${source} · v${o.version}`;
  if (original.is === "newer") return `${line}, original now v${original.version}`;
  return original.is === "gone" ? `${line} · original no longer available` : line;
}

/** What opening a file you already have says: "You already have this: Launch plan (v3)." and the file's version if another. */
export function haveLine(have: NonNullable<OpenFileOutput["have"]>, fileVersion: number): string {
  const line = `You already have this: ${have.title} (v${have.version}).`;
  return have.version === fileVersion ? line : `${line} This file holds v${fileVersion}.`;
}
