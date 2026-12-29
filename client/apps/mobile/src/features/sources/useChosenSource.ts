import { useState } from "react";

interface Choice {
  opening: string | null;
  /** undefined: nothing to choose from yet. "": the one chosen went away, and only the person chooses the next. */
  id: string | undefined;
  asks: boolean;
}

/**
 * The source chosen in a sheet. It stays for as long as it is among `sources`, whatever happens to the others. Once it is
 * gone nothing is chosen, also with one other left. Each `opening` begins at `start`.
 */
export function useChosenSource(sources: readonly { id: string }[], opening: string | null, start: string | undefined) {
  const [was, setWas] = useState<Choice>({ opening, id: start, asks: false });
  let now = was.opening === opening ? was : { opening, id: start, asks: false };
  if (now.id === undefined && start) now = { ...now, id: start };
  if (now.id && !sources.some((s) => s.id === now.id)) now = { ...now, id: "", asks: true };
  // Set while drawing: no picture in between shows the choice before.
  if (now !== was) setWas(now);
  return {
    to: now.id || undefined,
    /** Whether the person was asked to choose again since the sheet opened. */
    asks: now.asks,
    choose: (id: string) => setWas({ ...now, id }),
  };
}
