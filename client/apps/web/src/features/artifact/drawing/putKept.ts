// Puts a drawing that waits on this device where it belongs, without opening the board.
import { PlainError } from "@cadenza/app-transport";
import { drawingConflict } from "@cadenza/app-state/web";
import { S } from "@cadenza/strings";
import type { Services } from "../../../app/services.tsx";
import { Session, type Start } from "./session.ts";
import { lock } from "./unsavedDrawings.ts";

/** Holds a kept drawing's place among the tabs: the way to give it back, or nothing while another tab has it. */
function claim(name: string): Promise<(() => void) | undefined> {
  if (!navigator.locks) return Promise.resolve(() => undefined);
  return new Promise((got) => {
    const free = lock(name, false, (held) => got(held ? free : undefined));
  });
}

function why(s: Session): string {
  if (s.draft.waits) return S.drawing.stillEdited;
  if (s.conflict) return drawingConflict(s.conflict.version, s.conflict.name);
  return s.error || (s.offline ? S.drawing.offline : S.drawing.lost);
}

/** Throws with the words for the person when it can't go in now; it stays kept then. */
export async function putKept(app: Services, start: Start): Promise<void> {
  const s = new Session(app, start, () => undefined);
  const free = await claim(s.store.name);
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
