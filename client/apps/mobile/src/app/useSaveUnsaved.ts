// Saves canvas text in the background that could not be saved before its editor, or the app, closed.
import { useEffect } from "react";
import { saveUnsaved } from "@cadenza/app-state";
import { canvasSaved, unsavedCanvases } from "../features/canvas/unsavedCanvases";
import type { SourceConn } from "./connections";

/** ready: the text from before the app closed is back. */
export function useSaveUnsaved(ready: boolean, conns: Record<string, SourceConn>, say: (message: string) => void): void {
  useEffect(() => {
    if (!ready) return undefined;
    const stops = Object.values(conns)
      .filter((c) => c.signedIn)
      .map(({ client, sync, source }) =>
        saveUnsaved({ drafts: unsavedCanvases, source: source.id, client, connection: sync, say, onSaved: canvasSaved }),
      );
    return () => stops.forEach((stop) => stop());
  }, [ready, conns, say]);
}
