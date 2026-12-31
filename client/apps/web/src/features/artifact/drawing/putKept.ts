// Sends a drawing that waits on this device without opening the board: into its note, or a save that got no answer.
import { PlainError } from "@cadenza/app-transport";
import { drawingConflict } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import type { Services } from "../../../app/services.tsx";
import { Session, type Start } from "./session.ts";
import { lock, settling, underWay } from "./unsavedDrawings.ts";

/** Holds a kept drawing's place among the tabs: the way to give it back, or nothing while another tab has it. */
function claim(s: Session): Promise<(() => void) | undefined> {
  if (!navigator.locks) return Promise.resolve(() => undefined);
  return new Promise((got) => {
    const free = lock(s.store.name, false, (held) => {
      // Also when an editor took it since: what is kept is that editor's from then on.
      s.blocked = !held;
      got(held ? free : undefined);
    });
  });
}

function why(s: Session): string {
  if (s.draft.waits) return S.drawing.stillEdited;
  if (s.conflict) return drawingConflict(s.conflict.version, s.conflict.name);
  if (s.again) return S.drawing.noAnswer;
  return s.error || (s.offline ? S.drawing.offline : S.drawing.lost);
}

/** Throws with the words for the person when it can't go in now; it stays kept then. */
export async function putKept(app: Services, start: Start): Promise<void> {
  const s = new Session(app, start, () => undefined);
  // One press is one try.
  s.left = true;
  const free = await claim(s);
  if (!free) throw new PlainError(S.drawing.busy);
  try {
    // Another tab may have put it in meanwhile.
    if (!s.store.read()) return;
    await s.open();
    if (!(await s.save(true))) throw new PlainError(why(s));
  } finally {
    free();
  }
}

/**
 * Asks once more about a save of a closed editor that got no answer, by sending it as it was: the server knows it and
 * makes nothing twice. What was drawn since stays kept for the person. Gives why it has to be asked again, if it has to.
 */
export async function settleKept(app: Services, name: string): Promise<unknown> {
  const s = new Session(app, { title: "", kept: name, resolve: async () => "" }, () => undefined);
  s.left = true;
  const place = s.store.name;
  if (settling.has(place) || underWay.has(place)) return true;
  const free = await claim(s);
  if (!free) return true;
  settling.add(place);
  try {
    if (!s.store.read()) return undefined;
    await s.open();
    await s.settle();
    return s.failed ?? !!s.draft.sent;
  } finally {
    settling.delete(place);
    free();
  }
}
