// Who writes in the artifact on screen, for everything on it that says whose an answer, a comment or a version is.
import { createContext, useMemo } from "react";
import { isYours, onlyYou, writersOf, type Membership, type Who } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";

export interface Writers {
  who: Who;
  /** Set on somebody else's artifact: only your own words are yours to change there. */
  owner?: Membership["owner"];
  /** A person made it and no agent did: people read the comments on their versions. */
  yours?: boolean;
  /** Who that is, by name, when they shared it with you. */
  reader?: string;
  /** Who can answer beside you: a line, "" for nobody. */
  answering: string;
  /** The artifact on screen, where other artifacts can go with an answer or a comment. */
  attachTo?: string;
}

export const WritersContext = createContext<Writers>({ who: onlyYou, answering: "" });

export function useWriters(view: ThreadView | undefined, { owner, answering = "", attachTo }: Partial<Writers>): Writers {
  return useMemo(() => {
    const who = view ? writersOf(view, owner) : onlyYou;
    const yours = !!view && isYours(view.thread);
    return { who, owner, yours, reader: yours && owner ? who() : undefined, answering, attachTo };
  }, [view, owner, answering, attachTo]);
}
