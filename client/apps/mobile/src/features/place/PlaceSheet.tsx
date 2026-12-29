import { useEffect, useState } from "react";
import { useShell } from "../../app/shell";
import { placesOf } from "../../lib/newPlace";
import { placeAnswered } from "../../native/newPlace";
import { notePrefs } from "../../native/notePrefs";
import { Button } from "../../ui/Button";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { useChosenSource } from "../sources/useChosenSource";
import { PlaceChoice } from "./PlaceChoice";

/**
 * Asks where something new goes before it is made. For a note it asks once: the answer is kept as the setting, with
 * no tick to set.
 */
export function PlaceSheet(props: {
  visible: boolean;
  onClose: () => void;
  onPlace: (sourceId: string) => void;
  /** For a note: it can also stay on this phone only. */
  places?: ReturnType<typeof placesOf>;
  onPhone?: () => void;
}) {
  const { sources } = useShell();
  const places = props.places ?? placesOf(sources);
  const [keep, setKeep] = useState(false);
  useEffect(() => {
    setKeep(false);
  }, [props.visible]);
  const [only, ...others] = places;
  // The only one there is as the sheet opens needs no choosing. When one goes, no other is taken instead.
  const { to, asks, choose } = useChosenSource(places, props.visible, others.length ? undefined : only?.id);
  const once = !!props.onPhone;
  function go() {
    if (!to) return;
    void placeAnswered(to, keep || once);
    props.onPlace(to);
  }
  function stay() {
    void notePrefs.setFlag("notesOnPhone", true);
    props.onPhone?.();
  }
  return (
    <Sheet visible={props.visible} title="Where should it go?" onClose={props.onClose} testID="place-sheet">
      <PlaceChoice label="Sources" places={places} value={to} onChange={choose} asks={!once} keep={keep} onKeep={setKeep} />
      {asks && !to && places.length ? <Note>Choose a server.</Note> : null}
      <Note>
        {once ? "New notes go there from now on. You can change this in Settings." : "You can change this in Settings → New notes."}
      </Note>
      <Button title="Continue" kind="primary" disabled={!to} onPress={go} testID="place-go" />
      {props.onPhone ? <Button title="This phone only" kind="secondary" onPress={stay} testID="place-phone" /> : null}
    </Sheet>
  );
}
