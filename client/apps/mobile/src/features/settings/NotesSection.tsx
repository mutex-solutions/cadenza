import { useEffect, useState } from "react";
import { useShell } from "../../app/shell";
import { notePrefs, useNoteFlag } from "../../native/notePrefs";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";

/** Settings → Notes: who a new note starts for, and whether new notes stay on this phone. */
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
      <Note>New notes start as</Note>
      <CellGroup>
        <SheetItem
          kind="radio"
          label="Follow my access level"
          checked={start === "level"}
          onPress={() => choose("level")}
          testID="notes-start-level"
        />
        <SheetItem kind="radio" label="Only you" checked={start === "owner"} onPress={() => choose("owner")} testID="notes-start-owner" />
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
      <Note>With Settings sync on, “New notes start as” applies on your other devices too. The switch above is for this phone only.</Note>
    </>
  );
}
