import { useCallback, useEffect, useRef, type RefObject } from "react";
import { moveDraft, type DraftHold, type DraftText } from "@cadenza/app-state";
import { PlainError, type Client } from "@cadenza/app-transport";
import { useApp } from "../../context";
import { randomBytes } from "../../native/randomBytes";
import { unsavedCanvases } from "./unsavedCanvases";

interface Saving {
  latest: RefObject<DraftText>;
  dirty: RefObject<boolean>;
  loaded: RefObject<boolean>;
  settled: () => Promise<void>;
  save: () => Promise<void>;
}

export type MoveCanvas = (to: Client) => Promise<Awaited<ReturnType<typeof moveDraft>> | undefined>;

/** Moves what is on the screen to another source; undefined when the editor was closed meanwhile. */
export function useMoving(hold: DraftHold, owner: ReturnType<typeof unsavedCanvases.owner>, saving: Saving): MoveCanvas {
  const { client } = useApp();
  const { latest, dirty, loaded, settled, save } = saving;
  const closing = useRef<AbortController>(undefined);
  useEffect(() => () => closing.current?.abort(), []);
  return useCallback(
    async (to) => {
      const { signal } = (closing.current = new AbortController());
      try {
        const out = await moveDraft({
          hold,
          text: () => {
            if (!unsavedCanvases.isHere(owner)) throw new PlainError("Someone else is signed in now");
            return latest.current;
          },
          settle: settled,
          from: client,
          to,
          random: randomBytes,
          signal,
          onArrived: () => {
            dirty.current = false;
            loaded.current = false;
          },
        });
        return signal.aborted ? undefined : out;
      } catch (e) {
        if (signal.aborted) return undefined;
        // The save that was due was dropped for the move.
        if (dirty.current) void save().catch(() => undefined);
        throw e;
      }
    },
    [hold, owner, client, latest, dirty, loaded, settled, save],
  );
}
