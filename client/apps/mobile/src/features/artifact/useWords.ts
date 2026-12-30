import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  arrivedSpots,
  commentsWait,
  keepWhileSending,
  leftWords,
  settleSpots,
  UnsentMarks,
  writingOn,
  type Membership,
  type Unsent,
  type Words,
  type WordsStore,
} from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import type { ReadingPlace } from "../../lib/readingPlace";
import { unsent } from "../../lib/unsent";

/** The answers and comments this phone keeps for a source, as the shared rules read and write them. */
export function useWordsStore(): WordsStore {
  const { sourceId, client } = useApp();
  // What was on its way when the person signed out brings nothing back; each sign-in has its own client.
  const mark = useMemo(() => ({ client, at: unsent.mark(sourceId) }), [sourceId, client]);
  return useMemo(() => {
    const here = () => unsent.mark(sourceId) === mark.at;
    return {
      read: (key) => (here() ? unsent.read(sourceId, key) : {}),
      keep: (key, words) => {
        if (here()) unsent.keep(sourceId, key, words);
      },
      saved: () => unsent.saved(sourceId),
    };
  }, [sourceId, mark]);
}

/** The words written for one question or version of this source, how to change them, and how sendWords keeps those it sends. */
export function useWords(key: string): [Words, (words: Words) => void, (sent: Words) => (words: Words) => void] {
  const { sourceId } = useApp();
  const store = useWordsStore();
  const words = useSyncExternalStore(unsent.subscribe, () => unsent.read(sourceId, key));
  const keep = useCallback((w: Words) => store.keep(key, w), [store, key]);
  const whileSending = useCallback((sent: Words) => keepWhileSending(() => store.read(key), keep, sent), [store, key, keep]);
  return [words, keep, whileSending];
}

/**
 * What was written for a version (any version without one) and can't be sent any more. An open review's card keeps its
 * own words in view. owner is given on somebody else's artifact.
 */
export function useUnsent(view: ThreadView | undefined, postId?: string, owner?: Membership["owner"], viewsOnly = false): Unsent[] {
  const store = useWordsStore();
  const read = useCallback(
    () => (view ? leftWords(view, store.read, postId, owner, viewsOnly) : undefined),
    [view, store, postId, owner, viewsOnly],
  );
  const snapshot = useSyncExternalStore(unsent.subscribe, () => {
    const kept = read();
    return view && kept
      ? `${kept.unsent.map((u) => u.key + u.text).join()}:${kept.arrived.join()}:${arrivedSpots(view, store.read).join()}`
      : "";
  });
  useEffect(() => {
    for (const key of read()?.arrived ?? []) store.keep(key, {});
    if (view) settleSpots(view, store);
  }, [read, snapshot, view, store]);
  return read()?.unsent.filter((u) => viewsOnly || u.question?.status !== "open") ?? [];
}

/** Whether a version still has questions to answer. A review is closed by the next version, so it holds nobody. */
function asksOn(view: ThreadView | undefined, postId: string | undefined): boolean {
  return !!postId && !!view?.questions.some((q) => q.status === "open" && !q.review && q.post_id === postId);
}

/**
 * Which version is on screen: the one picked, else the latest. While someone writes on a version, or has a sheet open
 * over it, a new one doesn't take its place; it does once the words are sent or gone. A version with open questions or
 * comments that wait stays until the person asks for the new one. newer is the version that is waiting. One that was only in the copy
 * saved on this phone doesn't hold: what the server has by now shows first. place is where you were on this screen.
 */
export function useShownPost(view: ThreadView | undefined, sheetOpen: boolean, place: ReadingPlace, owner?: Membership["owner"]) {
  const { sourceId } = useApp();
  const [picked, pick] = useState(place.picked);
  const [following, setFollowing] = useState(place.following);
  const [stayed, setStayed] = useState(place.stayed);
  useEffect(() => {
    Object.assign(place, { picked, following, stayed });
  }, [place, picked, following, stayed]);
  const [savedPosts] = useState(() => view?.posts);
  const [live, setLive] = useState(false);
  const posts = view?.posts ?? [];
  const latest = posts[posts.length - 1];
  const words = useSyncExternalStore(
    unsent.subscribe,
    () => !!view && !!following && writingOn(view, following, (key) => unsent.read(sourceId, key), owner),
  );
  const comments = useSyncExternalStore(
    unsent.subscribe,
    () => !!following && commentsWait(following, (key) => unsent.read(sourceId, key)),
  );
  const at = posts.find((p) => p.id === following);
  const behind = !!at && at !== latest;
  const stays = behind && (stayed === following || comments || (live && asksOn(view, following)));
  if (stays && stayed !== following) setStayed(following);
  if (following !== latest?.id && !(behind && (stays || words || sheetOpen))) setFollowing(latest?.id);
  // Marking it read makes a new view with the same posts; an answer of the server has posts of its own.
  if (view && view.posts !== savedPosts && !live) setLive(true);
  const shown = posts.find((p) => p.id === picked) ?? at ?? latest;
  const showNewer = () => {
    pick(undefined);
    setStayed(undefined);
    setFollowing(latest?.id);
  };
  return { shown, pick, newer: (stays || (behind && words)) && shown === at ? latest?.id : undefined, showNewer };
}

const marks = new WeakMap<object, UnsentMarks>();

/** Tells the source while words for this artifact wait here to be sent, so that no agent archives it. */
export function useUnsentMark(id: string, view: ThreadView | undefined): void {
  const { client, sourceId } = useApp();
  const opened = useRef<string>(undefined);
  useEffect(() => {
    if (!view || view.thread.id !== id) return;
    const of = marks.get(client) ?? new UnsentMarks(client, (key) => unsent.read(sourceId, key), unsent.subscribe);
    marks.set(client, of);
    of.shown(view, opened.current !== id);
    opened.current = id;
  }, [client, sourceId, id, view]);
}
