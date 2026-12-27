import { useState } from "react";
import type { OpenPlace } from "./useBlockComments.tsx";

/** The part whose comments are open. It closes when you may only view from now on: your words are in the page's cards then. */
export function useOpenPlace(viewsOnly: boolean) {
  const [viewed, setViewed] = useState(viewsOnly);
  const [place, setPlace] = useState<OpenPlace | null>(null);
  if (viewed !== viewsOnly) {
    setViewed(viewsOnly);
    if (viewsOnly) setPlace(null);
  }
  return [place, setPlace] as const;
}
