// What opens for writing a canvas: the note page, or, on another source whose server is from before notes saved
// themselves, the editor with drafts and Publish. Such a server would publish and delete where a newer one keeps.
import { useEffect, useState } from "react";
import { askServerHas } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { lazy, LoadingBoundary } from "../../../app/lazy.ts";
import { unsentNotes } from "../../../app/keptNotes.ts";
import { sourceNames } from "../../sources/sourceNames.ts";
import { useServices } from "../../../app/services.tsx";
import { noTyping, restTyping } from "./typedAhead.ts";

const NotePage = lazy(() => import("./NotePage.tsx"));
const CanvasEditor = lazy(() => import("../editor/CanvasEditor.tsx"));

/** Whether the note has text here that the source did not get. It was written on the note page. */
const hasWords = (source: string, { id, draftId }: { id?: string; draftId?: string }) =>
  unsentNotes(source).some(({ entry }) => entry.note === (id ? `a:${id}` : `d:${draftId}`));

export default function EditScreen(props: { id?: string; draftId?: string }) {
  const { id, draftId } = props;
  const { client, source, sources } = useServices();
  // This server came with this page. Another source is asked, again on every opening: it may have been updated.
  const [notes, setNotes] = useState<boolean | "unknown" | undefined>(source ? undefined : true);
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    if (!source) return undefined;
    let live = true;
    askServerHas(client, "notes").then(
      (yes) => live && setNotes(yes),
      // The words show without the server, and each save asks it first (noteSending.ts).
      () => live && setNotes(hasWords(source.id, { id, draftId }) || "unknown"),
    );
    return () => {
      live = false;
    };
  }, [client, source, attempt, id, draftId]);
  // The other editor has fields of its own.
  useEffect(() => {
    if (notes === false) noTyping();
    if (notes === "unknown") restTyping();
  }, [notes]);
  const loading = <p className="muted lib-msg">{S.app.loading}</p>;
  if (notes === undefined) return loading;
  if (notes === "unknown")
    return (
      <p className="lib-msg" role="alert">
        Couldn't reach {source ? (sourceNames(sources.getState()).name(source.id) ?? source.name) : "the server"}.{" "}
        <button type="button" className="cz-link" onClick={() => setAttempt((n) => n + 1)}>
          {S.library.retry}
        </button>
      </p>
    );
  // The editor is a file of its own: the line stays until that one is here too.
  return <LoadingBoundary fallback={loading}>{notes ? <NotePage {...props} /> : <CanvasEditor {...props} />}</LoadingBoundary>;
}
