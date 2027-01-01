/** A new drawing that waits in this browser, opened from its row. The shell shows it: the row goes when the drawing is saved. */
import type { ComponentType } from "react";
import type { Services } from "../../../app/services.tsx";

export interface KeptRequest {
  /** What the browser keeps it under (unsavedDrawings.ts). */
  name: string;
  /** The row's own: a drawing for another source is saved there. */
  app: Services;
  base: string;
  /** Its window, which the row brings: without the server nothing more can be loaded. */
  Window: ComponentType<{ drawing: KeptRequest; onClose: () => void }>;
}
let open: ((drawing: KeptRequest) => void) | undefined;

export const openKeptDrawing = (drawing: KeptRequest) => open?.(drawing);

export function onKeptDrawing(f: (drawing: KeptRequest) => void): () => void {
  open = f;
  return () => {
    if (open === f) open = undefined;
  };
}
