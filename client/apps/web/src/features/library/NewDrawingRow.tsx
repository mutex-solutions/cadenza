/** New drawings this browser keeps because the server never got them: nothing else lists them, and the row opens them. */
import { useContext, useEffect, useState } from "react";
import { shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { words } from "../../app/unsentStore.ts";
import { HOME, onUnsaved } from "../../app/unsentWords.ts";
import { openKeptDrawing } from "../artifact/drawing/keptRequests.ts";
import type { Draft } from "../artifact/drawing/unsavedDrawings.ts";

/** The ones no artifact has yet: a new drawing, and copies made to edit. One for a note waits in the note. */
function newDrawings(source: string) {
  return words.all(source, "drawing").flatMap(([name, text]) => {
    if (name !== "new" && !name.startsWith("copy/")) return [];
    try {
      const { title, changed } = JSON.parse(text) as Draft;
      return [{ name, title, changed }];
    } catch {
      return []; // not ours to read
    }
  });
}

export function useNewDrawings() {
  const { source } = useServices();
  const at = source?.id ?? HOME;
  const [drawings, setDrawings] = useState(() => newDrawings(at));
  useEffect(() => {
    const look = () => setDrawings(newDrawings(at));
    const elsewhere = (e: StorageEvent) => (!e.key || e.key.includes("/drawing/")) && look();
    look();
    const off = onUnsaved(look);
    window.addEventListener("storage", elsewhere);
    return () => {
      off();
      window.removeEventListener("storage", elsewhere);
    };
  }, [at]);
  return drawings;
}

export function NewDrawingRow({
  drawing: { name, title, changed },
  now,
}: {
  drawing: ReturnType<typeof newDrawings>[number];
  now: number;
}) {
  const app = useServices();
  const base = useContext(PathBase);
  const shown = title.trim() || S.drawing.untitled;
  return (
    <li className="lrow">
      <button type="button" className="row" aria-label={S.member.notSavedRow(shown)} onClick={() => openKeptDrawing({ name, app, base })}>
        <span className="rtx">
          <span className="ttl">{shown}</span>
          <span className="what">{S.drawing.kept}</span>
          {changed && (
            <span className="meta" aria-hidden="true">
              <span className="when">{shortAgo(changed, now)}</span>
            </span>
          )}
        </span>
      </button>
    </li>
  );
}
