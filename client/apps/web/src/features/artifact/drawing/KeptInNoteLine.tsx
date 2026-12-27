import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import { Link } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { words } from "../../../app/unsentStore.ts";
import { HOME } from "../../../app/unsentWords.ts";
import { editPath } from "../paths.ts";
import { inNote, onKeptDrawings } from "./keptInNote.ts";

/** On a note's page: a new drawing for it waits in this browser, and the way to put it in. ids: the note's and its draft's. */
export function KeptInNoteLine({ ids: [id, draft] }: { ids: [string, string | undefined] }) {
  const source = useServices().source?.id ?? HOME;
  const waits = useSyncExternalStore(onKeptDrawings, () =>
    [id, draft].some((one) => one && words.read(source, "drawing", inNote(one)) !== null),
  );
  if (!waits) return null;
  return (
    <p className="cz-hint" role="status">
      {S.drawing.notInNote}{" "}
      <Link to={editPath(id)} className="cz-link">
        {S.drawing.open}
      </Link>
    </p>
  );
}
