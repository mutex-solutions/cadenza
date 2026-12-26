// Putting an earlier version back: it is added as a new version, and nothing is erased.
import type { ApiError, Client } from "@cadenza/app-transport";
import type { PublishOutput, ThreadView } from "@cadenza/app-transport/api";
import { versionTabs, workVersion } from "./versions.ts";

/** An earlier version that is on the screen, and what putting it back needs. */
export interface OlderVersion {
  artifactId: string;
  /** Its number in the version list. */
  n: number;
  /** The number it gets as a new version there. */
  next: number;
  seq: number;
  /** The newest post the person can see. */
  base: number;
}

/** The words both apps show. */
export const putBackWords = {
  older: "This is an older version.",
  action: "Put this version back",
  done: (v: OlderVersion) => `Version ${v.n} is back as version ${v.next}`,
  newer: "Something newer was added meanwhile. Look at it, then put this version back again.",
} as const;

/** The version on the screen if it can be put back: an earlier one of an artifact that isn't archived. */
export function olderVersion(view: ThreadView, postId: string | undefined): OlderVersion | undefined {
  const post = view.posts.find((p) => p.id === postId);
  const n = workVersion(view.posts, postId);
  const count = versionTabs(view.posts).filter((t) => t.n).length;
  if (!post || !n || n === count || view.thread.status === "archived") return undefined;
  return { artifactId: view.thread.id, n, next: count + 1, seq: post.seq, base: Math.max(...view.posts.map((p) => p.seq)) };
}

/** Puts it back, unless the artifact has something the person has not seen: then nothing changes and the error says so. */
export async function putVersionBack(client: Pick<Client, "call">, v: OlderVersion): Promise<PublishOutput> {
  try {
    return await client.call("artifact-put-back", { params: { id: v.artifactId }, body: { version: v.seq, base_version: v.base } });
  } catch (e) {
    // Only that refusal names the artifact. One with a reason has words of its own: "Long is writing in this canvas now".
    const { kind, artifactId, reason } = e as Partial<ApiError>;
    throw kind === "conflict" && artifactId && !reason ? new Error(putBackWords.newer) : e;
  }
}
