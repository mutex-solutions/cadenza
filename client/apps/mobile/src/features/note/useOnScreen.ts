import { useEffect } from "react";
import { openNotes } from "./openNotes";

/** Its source stays on the phone while an editor is open: the newest letters may not be written down yet. */
export function useOnScreen(source: string, slot: string): void {
  useEffect(() => {
    openNotes.add(source, slot);
    return () => openNotes.remove(source, slot);
  }, [source, slot]);
}
