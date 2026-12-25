import { useApp } from "../../context";
import type { MoveCanvas } from "./useMoving";

/**
 * The draft's row in the library, which the phone keeps: once this editor published, discarded or moved the draft it
 * opened, the source lists it no more, and its row must not come back from the phone.
 */
export function useDraftRow(draftId: string | undefined) {
  const { drafts } = useApp();
  const drop = () => void (draftId && drafts.gone(draftId));
  return {
    drop,
    published:
      <A extends unknown[]>(publish: (...a: A) => Promise<string>) =>
      async (...a: A) => {
        const id = await publish(...a);
        drop();
        return id;
      },
    moved:
      (move: MoveCanvas): MoveCanvas =>
      async (to) => {
        const out = await move(to);
        if (out) drop();
        return out;
      },
  };
}
