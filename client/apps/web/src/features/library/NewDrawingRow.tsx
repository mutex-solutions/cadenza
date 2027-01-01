/** New drawings this browser keeps because the server never got them: nothing else lists them, and the row opens them. */
import { useContext, useEffect, useState, useSyncExternalStore } from "react";
import { isGone, shortAgo } from "@cadenza/app-state";
import type { Client } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { navigate, PathBase } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { words } from "../../app/unsentStore.ts";
import { HOME, unsavedKept } from "../../app/unsentWords.ts";
import KeptDrawing from "../artifact/drawing/KeptDrawing.tsx";
import { openKeptDrawing } from "../artifact/drawing/keptRequests.ts";
import { editPath, NEW_CANVAS_PATH } from "../artifact/paths.ts";
import { noteOf, onKeptDrawings } from "../artifact/drawing/keptInNote.ts";
import type { Draft } from "../artifact/drawing/unsavedDrawings.ts";
import { TitleLine } from "./RowText.tsx";

/** The ones no artifact has yet: a new drawing, copies made to edit, and one for a note, which only the open note shows too. */
function newDrawings(source: string) {
  return words.all(source, "drawing").flatMap(([name, text]) => {
    if (name !== "new" && !name.startsWith("copy/") && !noteOf(name)) return [];
    try {
      const { id, title, changed } = JSON.parse(text) as Draft;
      return [{ name, id, title, changed }];
    } catch {
      return []; // not ours to read
    }
  });
}

export function useNewDrawings() {
  const { source, library } = useServices();
  const at = source?.id ?? HOME;
  const [drawings, setDrawings] = useState(() => newDrawings(at));
  useEffect(() => {
    const look = () => setDrawings(newDrawings(at));
    look();
    return onKeptDrawings(look);
  }, [at]);
  // Without tab locks a stored drawing's later strokes can wait here too: its own row says so, and hears of other tabs.
  useEffect(() => {
    if (navigator.locks) return;
    const elsewhere = (e: StorageEvent) => e.key?.includes("/drawing/") && unsavedKept();
    window.addEventListener("storage", elsewhere);
    return () => window.removeEventListener("storage", elsewhere);
  }, []);
  const items = useSyncExternalStore(library.subscribe, () => library.getState().items);
  return navigator.locks ? drawings : drawings.filter(({ id }) => !id || !items.some((item) => item.id === id));
}

/** Where the note is written that a drawing waits for, by the id it had then. Nothing when the server has no such note. */
async function notePath(client: Client, id: string): Promise<string | undefined> {
  const draft = `${NEW_CANVAS_PATH}/${encodeURIComponent(id)}`;
  const isDraft = id.startsWith("d_");
  try {
    if (!isDraft) await client.call("thread-view", { params: { id } });
    const canvas = isDraft ? (await client.call("draft", { params: { id } })).artifact_id : id;
    return canvas ? editPath(canvas) : draft;
  } catch (e) {
    if (isGone(e)) return undefined;
    // Not knowing it, the note's own page says what is wrong, and tries again.
    return isDraft ? draft : editPath(id);
  }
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
  const note = noteOf(name);
  const open = async () => {
    const path = note && (await notePath(app.client, note));
    if (path) navigate(base + path);
    // Its note is gone, or never was: it becomes a drawing of its own.
    else openKeptDrawing({ name, app, base, Window: KeptDrawing });
  };
  const shown = title.trim() || S.drawing.untitled;
  return (
    <li className="lrow">
      <button type="button" className="row" aria-label={S.member.notSavedRow(shown)} onClick={() => void open()}>
        <span className="rtx">
          <TitleLine when={changed ? shortAgo(changed, now) : ""}>{shown}</TitleLine>
          <span className="what">{note ? S.drawing.keptInNote : S.drawing.kept}</span>
        </span>
      </button>
    </li>
  );
}
