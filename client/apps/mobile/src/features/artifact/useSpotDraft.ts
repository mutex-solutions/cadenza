import { useCallback, useSyncExternalStore } from "react";
import { keepSpotDraft, spotDraft } from "@cadenza/app-state";
import type { Spot } from "@cadenza/app-transport/api";
import { unsent } from "../../lib/unsent";
import { useWordsStore } from "./useWords";

/** The words begun for a comment on a part, kept on the phone until they are sent or collected. */
export function useSpotDraft(target: { postId: string; spot: Spot } | null): [string, (text: string) => void] {
  const store = useWordsStore();
  const text = useSyncExternalStore(unsent.subscribe, () => (target ? spotDraft(store.read, target.postId, target.spot) : ""));
  const keep = useCallback(
    (next: string) => {
      if (target) keepSpotDraft(store, target.postId, target.spot, next);
    },
    [store, target],
  );
  return [text, keep];
}
