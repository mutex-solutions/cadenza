/** Change, for a page that isn't made yet: where it lives and what holds for it. */
import type { PageChoices, PublishPlace } from "@cadenza/app-state";
import { Button } from "../../ui/Button";
import { HostCanError } from "./HostCanError";
import { PageForm } from "./PageForm";
import { PagePlaces } from "./PagePlaces";
import { useHostCan } from "./useHostCan";

export function NewPageChoices(props: {
  choices: PageChoices;
  onChange: (choices: PageChoices) => void;
  places: PublishPlace[];
  place: PublishPlace | undefined;
  onPlace: (p: PublishPlace) => void;
  onDone: () => void;
  noSync: boolean;
}) {
  const { choices, onChange, places } = props;
  const host = useHostCan(props.place?.hostId);
  return (
    <>
      <PageForm
        value={choices}
        onChange={(v) => onChange({ ...choices, ...v, days: v.days ?? 0 })}
        canEnd={host.can?.setPages}
        syncLine="New versions go to the page on their own."
        noSync={props.noSync}
      />
      <HostCanError of={host} />
      {places.length > (props.place ? 1 : 0) ? <PagePlaces places={places} place={props.place} onPlace={props.onPlace} /> : null}
      <Button title="Done" kind="primary" onPress={props.onDone} testID="choices-done" />
    </>
  );
}
