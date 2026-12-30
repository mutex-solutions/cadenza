import { useEffect, useMemo, useState } from "react";
import { ofSignedIn } from "@cadenza/app-state";
import { useLibrary, useShell } from "../../app/shell";
import type { KeptDraft } from "../../lib/kept/drafts";
import { onCanvasSaved, onUnsavedChange, unsavedNewCanvases, type UnsavedCanvas } from "../canvas/unsavedCanvases";

/** A new canvas nobody published yet, and the source it waits on. */
export interface NewDraft {
  sourceId: string;
  /** None until it is saved for the first time. */
  id?: string;
  title: string;
  /** What it is called without a title. */
  firstLine?: string;
  updatedAt: number;
  /** What was typed last is only on this phone. */
  unsaved: boolean;
}

/** One source's rows: what it lists, with the text that is only on the phone in place of what it has. */
function rowsOf(sourceId: string, drafts: KeptDraft[], unsaved: UnsavedCanvas[]): NewDraft[] {
  const own = new Set(unsaved.map((u) => u.draft));
  return [
    ...unsaved.map((u) => ({ sourceId, id: u.draft, title: u.title, updatedAt: u.at, unsaved: true })),
    ...drafts
      .filter((d) => !own.has(d.id))
      .map((d) => ({ sourceId, id: d.id, title: d.title, firstLine: d.first_line, updatedAt: d.updated_at, unsaved: false })),
  ];
}

/**
 * New canvases on every signed-in source, newest first: at once those kept on the phone, then what each source says. It
 * asks again when `again` changes, a canvas was saved in the background, one changed on another device, or a source can
 * be reached again; one that can't be reached keeps the rows it had.
 */
export function useNewDrafts(again: number, phoneOnly = false): NewDraft[] {
  const { sources } = useShell();
  const { libs } = useLibrary();
  const signedIn = useMemo(
    () => (phoneOnly ? [] : Object.entries(sources.conns ?? {}).filter(([, c]) => c.signedIn)),
    [sources.conns, phoneOnly],
  );
  const away = libs
    .filter((l) => l.signedIn && !l.reachable)
    .map((l) => l.source.id)
    .join(" ");
  const [listed, setListed] = useState<Record<string, KeptDraft[]>>({});
  const [unsaved, setUnsaved] = useState<Record<string, UnsavedCanvas[]>>({});
  const [saves, setSaves] = useState(0);
  useEffect(() => onCanvasSaved(() => setSaves((n) => n + 1)), []);
  const { onChange } = sources;
  useEffect(
    () =>
      onChange?.((id, kind) => {
        if ((!kind || kind === "draft.changed") && signedIn.some(([own]) => own === id)) setSaves((n) => n + 1);
      }),
    [onChange, signedIn],
  );
  useEffect(() => {
    const look = () => setUnsaved(Object.fromEntries(signedIn.map(([id, c]) => [id, unsavedNewCanvases(id, c.client)])));
    look();
    return onUnsavedChange(look);
  }, [signedIn]);
  useEffect(() => {
    let live = true;
    // Whoever signs in to a source next starts without the rows of the one before.
    setListed((had) => ofSignedIn(had, Object.fromEntries(signedIn)));
    for (const [id, c] of signedIn)
      void c.drafts.kept().then((drafts) => {
        if (live) setListed((had) => (had[id] ? had : { ...had, [id]: drafts }));
      });
    return () => {
      live = false;
    };
  }, [signedIn]);
  useEffect(() => {
    let live = true;
    for (const [id, c] of signedIn)
      c.drafts.load().then(
        (drafts) => {
          if (live) setListed((had) => ({ ...had, [id]: drafts }));
        },
        () => undefined, // The library says when a source can't be reached.
      );
    return () => {
      live = false;
    };
  }, [signedIn, saves, again, away]);
  return useMemo(
    () => signedIn.flatMap(([id]) => rowsOf(id, listed[id] ?? [], unsaved[id] ?? [])).sort((a, b) => b.updatedAt - a.updatedAt),
    [signedIn, listed, unsaved],
  );
}
