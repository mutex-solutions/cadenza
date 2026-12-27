import { useSyncExternalStore } from "react";
import { S } from "@cadenza/strings";
import type { PostView } from "@cadenza/app-transport/api";
import { Link } from "../../../app/router.tsx";
import { useServices } from "../../../app/services.tsx";
import { words } from "../../../app/unsentStore.ts";
import { HOME } from "../../../app/unsentWords.ts";
import { editPath } from "../paths.ts";
import { inNote, onKeptDrawings, withoutPlace } from "./keptInNote.ts";

/**
 * On a note's page: a drawing for it waits in this browser with no place in the text, and the way to put it in. ids: the
 * note's and its draft's; newest: its newest version.
 */
export function KeptInNoteLine({ ids: [id, draft], newest }: { ids: [string, string | undefined]; newest: PostView | undefined }) {
  const source = useServices().source?.id ?? HOME;
  const waits = useSyncExternalStore(onKeptDrawings, () =>
    [id, draft].some((one) => one && words.read(source, "drawing", inNote(one)) !== null),
  );
  const takenOut = useSyncExternalStore(onKeptDrawings, () => {
    const files = newest?.attachments.flatMap((a) => a.file ?? []);
    return !!files && !!withoutPlace(source, id, files, newest?.summary ?? "");
  });
  if (!waits && !takenOut) return null;
  return (
    <p className="cz-hint" role="status">
      {waits ? S.drawing.notInNote : S.drawing.takenOut}{" "}
      <Link to={editPath(id)} className="cz-link">
        {S.drawing.editNote}
      </Link>
    </p>
  );
}
