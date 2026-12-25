import { useState } from "react";
import { sourceHint } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { ASK_AGAIN, placeOfSource, placesOf } from "../../lib/newPlace";
import { savePlace, useSavedPlace } from "../../native/newPlace";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { SheetItem } from "../../ui/SheetItem";

/** Settings → New notes and uploads: the source they go to, or Ask every time. */
export function NewPlaceSection() {
  const { sources, toast } = useShell();
  const kept = useSavedPlace();
  const [changed, setChanged] = useState<string>();
  const list = sources.list ?? [];
  if (kept === undefined || !list.length) return null;
  const open = placesOf(sources);
  const now = changed ?? kept;
  const chosen = list.find((s) => placeOfSource(s.id) === now);
  // A chosen source that is signed out stays in sight, so it's clear why the phone asks.
  const shown = list.filter((s) => open.includes(s) || s === chosen);
  function choose(place: string) {
    setChanged(place);
    savePlace(place).catch((e: unknown) => {
      setChanged(now);
      toast(errorText(e));
    });
  }
  return (
    <>
      <SectionLabel>New notes and uploads</SectionLabel>
      <Note>Where new canvases, uploads and what you share into Cadenza go. Only for this phone: settings sync leaves it out.</Note>
      <CellGroup>
        <SheetItem kind="radio" label="Ask every time" checked={!chosen} onPress={() => choose("")} testID="new-place-ask" />
        {shown.map((s) => (
          <SheetItem
            key={s.id}
            kind="radio"
            label={s.name}
            hint={open.includes(s) ? sourceHint(list, s) : "Signed out. The phone asks until you sign in again."}
            checked={s === chosen}
            onPress={() => choose(placeOfSource(s.id))}
            testID={`new-place-${s.id}`}
          />
        ))}
      </CellGroup>
      {open.length === 1 && now !== ASK_AGAIN && (!chosen || open.includes(chosen)) ? (
        <Note>With only one source signed in, uploads go there. For a note the phone asks whether it stays on this phone only.</Note>
      ) : null}
    </>
  );
}
