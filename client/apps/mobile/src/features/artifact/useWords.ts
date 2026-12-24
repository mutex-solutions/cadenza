import { useCallback, useEffect, useState, useSyncExternalStore } from "react";
import { unsentWords, writingOn, type Unsent, type Words } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { unsent } from "../../lib/unsent";

/** The words written for one question or version of this source, and how to change them. */
export function useWords(key: string): [Words, (words: Words) => void] {
  const { sourceId } = useApp();
  const words = useSyncExternalStore(unsent.subscribe, () => unsent.read(sourceId, key));
  const keep = useCallback((w: Words) => unsent.keep(sourceId, key, w), [sourceId, key]);
  return [words, keep];
}

/**
 * What was written for a version (any version without one) and can't be sent any more. An open review's card keeps its
 * own words in view.
 */
export function useUnsent(view: ThreadView | undefined, postId?: string): Unsent[] {
  const { sourceId } = useApp();
  const read = useCallback(
    () => (view ? unsentWords(view, (key) => unsent.read(sourceId, key), postId) : undefined),
    [view, sourceId, postId],
  );
  const snapshot = useSyncExternalStore(unsent.subscribe, () => {
    const kept = read();
    return kept ? `${kept.unsent.map((u) => u.key).join()}:${kept.arrived.join()}` : "";
  });
  useEffect(() => {
    for (const key of read()?.arrived ?? []) unsent.keep(sourceId, key, {});
  }, [read, snapshot, sourceId]);
  return read()?.unsent.filter((u) => u.question.status !== "open") ?? [];
}

/**
 * Which version is on screen: the one picked, else the latest. While someone writes on a version, or has a sheet open
 * over it, a new one doesn't take its place; it does once the words are sent or gone.
 */
export function useShownPost(view: ThreadView | undefined, sheetOpen: boolean) {
  const { sourceId } = useApp();
  const [picked, pick] = useState<string>();
  const [following, setFollowing] = useState<string>();
  const posts = view?.posts ?? [];
  const latest = posts[posts.length - 1];
  const words = useSyncExternalStore(
    unsent.subscribe,
    () => !!view && !!following && writingOn(view, following, (key) => unsent.read(sourceId, key)),
  );
  const at = posts.find((p) => p.id === following);
  if (following !== latest?.id && !(at && (words || sheetOpen))) setFollowing(latest?.id);
  return { shown: posts.find((p) => p.id === picked) ?? at ?? latest, pick };
}
