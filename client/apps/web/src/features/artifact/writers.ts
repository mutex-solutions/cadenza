// Who writes in the artifact on screen, for everything on it that says whose an answer, a comment or a version is.
import { createContext, useMemo } from "react";
import { isYours, onlyYou, unknownOwner, writersOf, type Membership, type Who } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";

export interface Writers {
  who: Who;
  /** Set on somebody else's artifact: only your own words are yours to change there. */
  owner?: Membership["owner"];
  /** The same for what is yours to change: unknownOwner until it is certain whose the artifact is. */
  judge?: Membership["owner"];
  /** A person made it and no agent did: people read the comments on their versions. */
  yours?: boolean;
  /** Who that is, by name, when they shared it with you. */
  reader?: string;
  /** Who can answer beside you: a line, "" for nobody. */
  answering: string;
  /** The artifact your words are on, where other artifacts can go with them. */
  attachTo?: string;
}

export const WritersContext = createContext<Writers>({ who: onlyYou, answering: "" });

export function useWriters(
  view: ThreadView | undefined,
  { owner, known, answering, attachTo }: Pick<Writers, "owner" | "answering" | "attachTo"> & { known: boolean },
): Writers {
  return useMemo(() => {
    const judge = owner ?? (known ? undefined : unknownOwner);
    const who = view ? writersOf(view, judge) : onlyYou;
    const yours = !!view && isYours(view.thread);
    return { who, owner, judge, yours, reader: yours && owner ? who() : undefined, answering, attachTo };
  }, [view, owner, known, answering, attachTo]);
}
