import { useState } from "react";
import { keepChosen, type Chosen } from "@cadenza/app-state";

/**
 * The source chosen in a sheet, by the rule of keepChosen: once it is gone nothing is chosen until the person chooses.
 * Each `opening` begins at `start`.
 */
export function useChosenSource(sources: readonly { id: string }[], opening: unknown, start: string | undefined) {
  const [was, setWas] = useState<Chosen>({ opening, id: undefined, asks: false });
  const now = keepChosen(was, sources, opening, start);
  // Set while drawing: no picture in between shows the choice before.
  if (now !== was) setWas(now);
  return {
    to: now.id || undefined,
    /** Whether the person was asked to choose again since the sheet opened. */
    asks: now.asks,
    choose: (id: string) => setWas({ ...now, id }),
  };
}
