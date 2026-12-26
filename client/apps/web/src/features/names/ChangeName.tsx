/** Changing your @name: what a change does is said before it happens. The first choice is free and says less. */
import { useState, useSyncExternalStore, type FormEvent } from "react";
import { NameChoice } from "@cadenza/app-state";
import type { PeopleSettings } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, Dialog } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { breakAtDots } from "./breakAtDots.tsx";
import { NameInput } from "./NameInput.tsx";

const words = S.names.dialog;

export function ChangeName({
  people,
  start,
  onClose,
  onChanged,
}: {
  people: PeopleSettings;
  start: string;
  onClose: () => void;
  onChanged: (p: PeopleSettings) => void;
}) {
  const { client } = useServices();
  const [choice] = useState(() => new NameChoice(client, people, start));
  const s = useSyncExternalStore(choice.subscribe, choice.getState);
  const live = people.handle;
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const now = await choice.save();
    if (!now) return;
    onChanged(now);
    // Chosen elsewhere meanwhile: the dialog says so, and what changing that one would do.
    if (choice.getState().done) onClose();
  };
  // While it saves, closing would hide a change that still happens.
  const close = () => {
    if (!s.busy) onClose();
  };
  return (
    <Dialog title={live ? words.title : words.firstTitle} onClose={close}>
      <form className="form" onSubmit={(e) => void submit(e)} noValidate>
        <NameInput label={live ? words.label : S.names.label} state={s} onType={(t) => choice.type(t)} onPick={(n) => choice.pick(n)} />
        {(live ? [words.atOnce, words.old(live), words.again] : [words.first]).map((line) => (
          <p key={line} className="dlg-hint name-says">
            {breakAtDots(line)}
          </p>
        ))}
        {s.unsaved && (
          <p className="name-unsaved" role="alert">
            {!s.unsure && <b>{S.names.couldntSave}</b>} {s.unsaved}
          </p>
        )}
        <div className="dlg-actions">
          <Button onClick={close} disabled={s.busy}>
            Cancel
          </Button>
          <Button variant="pri" type="submit" busy={s.busy}>
            {live ? words.save : words.firstSave}
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
