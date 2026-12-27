import { useEffect, useState } from "react";
import { noteWords } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { notePrefs, useNoteFlag } from "../../native/notePrefs";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";

/** Settings → Notes: whether agents see a new note, and whether new notes stay on this phone. */
export function NotesSection() {
  const { settingsSync } = useShell();
  const [start, setStart] = useState<"level" | "owner">();
  const [onPhone, setOnPhone] = useNoteFlag("notesOnPhone");
  useEffect(() => {
    let live = true;
    void notePrefs.start().then((s) => live && setStart(s));
    return () => {
      live = false;
    };
  }, []);
  if (start === undefined || onPhone === undefined) return null;
  const choose = (next: "level" | "owner") => {
    setStart(next);
    void notePrefs.setStart(next).then(() => settingsSync?.syncNow().catch(() => undefined));
  };
  return (
    <>
      <SectionLabel>Notes</SectionLabel>
      <Note>{noteWords.newNotes}</Note>
      <CellGroup>
        <SheetItem
          kind="radio"
          icon="me"
          label={noteWords.onlyYou}
          hint={noteWords.onlyYouHint}
          checked={start === "owner"}
          onPress={() => choose("owner")}
          testID="notes-start-owner"
        />
        <SheetItem
          kind="radio"
          icon="agents"
          label={noteWords.seeTitle}
          hint={noteWords.seeTitleHint}
          checked={start === "level"}
          onPress={() => choose("level")}
          testID="notes-start-level"
        />
      </CellGroup>
      <CellGroup>
        <SheetItem
          kind="switch"
          label="Keep new notes on this phone only"
          hint="They stay off every server, and no agent sees them, until you move them."
          checked={onPhone}
          onPress={() => setOnPhone(!onPhone)}
          testID="notes-on-phone"
        />
      </CellGroup>
      <Note>With Settings sync on, “New notes” applies on your other devices too. The switch above is for this phone only.</Note>
    </>
  );
}
