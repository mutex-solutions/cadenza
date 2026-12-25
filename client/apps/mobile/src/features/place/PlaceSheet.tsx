import { useEffect, useState } from "react";
import { useShell } from "../../app/shell";
import { placesOf } from "../../lib/newPlace";
import { placeAnswered } from "../../native/newPlace";
import { notePrefs } from "../../native/notePrefs";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { PlaceChoice } from "./PlaceChoice";

/** Asks where something new goes before it is made. */
export function PlaceSheet(props: {
  visible: boolean;
  onClose: () => void;
  onPlace: (sourceId: string) => void;
  /** For a note: it can also stay on this phone only. */
  onPhone?: () => void;
}) {
  const { sources } = useShell();
  const places = placesOf(sources);
  const [picked, setPicked] = useState<string>();
  const [keep, setKeep] = useState(false);
  useEffect(() => {
    setPicked(undefined);
    setKeep(false);
  }, [props.visible]);
  // One that signed out meanwhile can't take it.
  const to = places.find((p) => p.id === picked)?.id;
  function go() {
    if (!to) return;
    void placeAnswered(to, keep);
    props.onPlace(to);
  }
  function stay() {
    if (keep) void notePrefs.setFlag("notesOnPhone", true);
    props.onPhone?.();
  }
  return (
    <Sheet visible={props.visible} title="Where should it go?" onClose={props.onClose} testID="place-sheet">
      <PlaceChoice label="Sources" places={places} value={to} onChange={setPicked} asks keep={keep} onKeep={setKeep} />
      <Note>You can change this in Settings → New notes and uploads.</Note>
      <Button title="Continue" kind="primary" disabled={!to} onPress={go} testID="place-go" />
      {props.onPhone ? <Button title="This phone only" kind="secondary" onPress={stay} testID="place-phone" /> : null}
    </Sheet>
  );
}
