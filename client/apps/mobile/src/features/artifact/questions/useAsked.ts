import { useCallback, useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { askedOn, commentsOf, settleSend, wordsKey, type Place } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import type { ReadingPlace } from "../../../lib/readingPlace";
import { unsent } from "../../../lib/unsent";
import { useWordsStore } from "../useWords";

const samePlace = (a: Place, b: Place) => a.attachment === b.attachment && a.block === b.block && a.page === b.page;

/**
 * The questions of the version on screen in reading order, what waits to be sent, and the question you are at. That one
 * stays when it is answered or taken back: only an arrow or the list moves on.
 */
export function useAsked(view: ThreadView | undefined, postId: string | undefined, place: ReadingPlace) {
  const store = useWordsStore();
  const [missing, setMissing] = useState<{ post?: string; places: Place[] }>({ places: [] });
  const [current, setCurrent] = useState(place.question);
  useEffect(() => {
    place.question = current;
  }, [place, current]);
  const words = useSyncExternalStore(unsent.subscribe, () =>
    JSON.stringify([...(view?.questions ?? []).map((q) => store.read(wordsKey.answer(q.id))), postId && commentsOf(store.read, postId)]),
  );
  const asked = useMemo(
    () => (view ? askedOn(view, postId, store.read, (at) => missing.post !== postId || !missing.places.some((p) => samePlace(p, at))) : []),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- words says when what the store holds changed
    [view, postId, store, missing, words],
  );
  // eslint-disable-next-line react-hooks/exhaustive-deps -- see above
  const comments = useMemo(() => commentsOf(store.read, postId), [store, postId, words]);

  const here = asked.some((a) => a.q.id === current);
  const first = asked.find((a) => a.state === "open");
  // At first you are at the question on top; one inside the post is for you to come to.
  if (!here && first && !first.at) setCurrent(first.q.id);

  useEffect(() => {
    if (view) settleSend(view, store);
  }, [view, store]);

  /** The page doesn't have the part of these: they go to the top. */
  const unplaced = useCallback(
    (ids: string[]) =>
      setMissing((was) => {
        const more = asked.flatMap((a): Place[] => (a.at && ids.includes(a.q.id) ? [a.at] : []));
        const had = was.post === postId ? was.places : [];
        return { post: postId, places: [...had, ...more.filter((m) => !had.some((h) => samePlace(h, m)))] };
      }),
    [asked, postId],
  );
  return { store, asked, comments, current: here ? current : undefined, setCurrent, unplaced };
}
