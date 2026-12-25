// Where you are in an artifact, kept with the page in the browser's history: Back and a reload return to it.

interface Here {
  /** The version you picked, or the one of the question you were at. */
  post?: string;
  /** The latest version at that moment: a newer one is then news. */
  latest?: string;
  question?: string;
}

export function readHere(): Here {
  const state = history.state as { here?: Here } | null;
  return state?.here ?? {};
}

export function keepHere(here: Here): void {
  history.replaceState({ ...(history.state as object | null), here }, "");
}
