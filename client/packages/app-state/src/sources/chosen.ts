// What is chosen among places something can go to, while the places come and go.

export interface Chosen {
  /** What the choice is for: another one begins anew. */
  opening: unknown;
  /** undefined: nothing to choose from yet. "": nothing is chosen, and only the person chooses. */
  id: string | undefined;
  /** Whether the person has to choose since the opening, also with one place left: the chosen one went, or all but one before a choice. */
  asks: boolean;
}

/**
 * The choice as the places are now. It stays for as long as it is among them, whatever happens to the others. Once it is
 * gone nothing is chosen, also with one other left, and also when it comes back. Each opening begins at `start`; without
 * one, among places there are, the person chooses. Gives `was` itself when nothing changed.
 */
export function keepChosen(was: Chosen, places: readonly { id: string }[], opening: unknown, start: string | undefined): Chosen {
  let now = was.opening === opening ? was : { opening, id: start, asks: false };
  if (now.id === undefined && (start || places.length)) now = { ...now, id: start ?? "" };
  if (now.id && !places.some((p) => p.id === now.id)) now = { ...now, id: "", asks: true };
  if (now.id === "" && !now.asks && places.length === 1) now = { ...now, asks: true };
  return now;
}
