import { useEffect, useMemo, useState } from "react";
import { useShell } from "../../app/shell";
import { placesOf } from "../../lib/newPlace";
import { notePrefs, useNoteFlag } from "../../native/notePrefs";
import { useSavedPlace } from "../../native/newPlace";
import { agentsAnswer } from "./noteAnswer";
import { useLevels } from "./serverFacts";

/** How new notes start, where they go, and what agents get of them. */
export function useNotes() {
  const { sources } = useShell();
  const [start, setStart] = useState<"level" | "owner">();
  const [onPhone, setOnPhone] = useNoteFlag("notesOnPhone");
  const saved = useSavedPlace();
  const open = useMemo(() => placesOf(sources), [sources]);
  const levels = useLevels(open.map((s) => sources.conns[s.id]?.client).filter((c) => c !== undefined));
  useEffect(() => {
    let live = true;
    void notePrefs.start().then((s) => live && setStart(s));
    return () => {
      live = false;
    };
  }, []);
  const levelOf = (id: string) => levels[open.findIndex((s) => s.id === id)];
  return {
    ready: start !== undefined && onPhone !== undefined && saved !== undefined,
    start,
    setStart,
    onPhone,
    setOnPhone,
    saved: saved ?? "",
    levelOf,
    answer: (place: string) => agentsAnswer(sources, place, levelOf),
  };
}
