// Who writes in the artifact on screen, for everything on it that says whose an answer, a comment or a version is.
import { createContext, useMemo } from "react";
import { onlyYou, writersOf, type Membership, type Who } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";

export interface Writers {
  who: Who;
  /** Set on somebody else's artifact: only your own words are yours to change there. */
  owner?: Membership["owner"];
  /** Who can answer beside you: a line, "" for nobody. */
  answering: string;
  /** The artifact on screen, where other artifacts can go with an answer or a comment. */
  attachTo?: string;
}

export const WritersContext = createContext<Writers>({ who: onlyYou, answering: "" });

export function useWriters(view: ThreadView | undefined, { owner, answering = "", attachTo }: Partial<Writers>): Writers {
  return useMemo(() => ({ who: view ? writersOf(view, owner) : onlyYou, owner, answering, attachTo }), [view, owner, answering, attachTo]);
}
