import { useEffect, useState } from "react";
import type { Asked } from "@cadenza/app-state";
import type { QuestionAct } from "../../../lib/hostQuestions";
import { STORE_KEYS } from "../../../lib/storeKeys";
import { secureStore } from "../../../native/secureStore";

/** What says that you know the buttons now. */
const ANSWERS: readonly QuestionAct[] = ["send", "queue", "skip"];

/**
 * The question whose card says what Add to queue and Skip do: the first open one, until you have answered on this phone.
 * It stays that one while the artifact is open, so a card never changes its height under the reader.
 */
export function useQueueHint(asked: readonly Asked[]) {
  const [fresh, setFresh] = useState(false);
  const [on, setOn] = useState<string>();
  useEffect(() => {
    let live = true;
    const known = secureStore.getItemAsync(STORE_KEYS.answeredBefore).catch(() => null);
    void known.then((v) => live && setFresh(v !== "1"));
    return () => {
      live = false;
    };
  }, []);
  const first = asked.find((a) => a.state === "open")?.q.id;
  if (fresh && !on && first) setOn(first);
  return {
    on,
    acted: (what: QuestionAct) => {
      // Not written: the hint shows once more, which holds nothing up.
      if (fresh && ANSWERS.includes(what)) void secureStore.setItemAsync(STORE_KEYS.answeredBefore, "1").catch(() => undefined);
    },
  };
}
