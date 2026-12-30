/** One person on an artifact: how they came, what they may do, and Remove. */
import { useState } from "react";
import {
  linkToRenew,
  personKey,
  setSharePerson,
  sharedName,
  sharedPersonLine,
  removePersonWords,
  type ShareRole,
} from "@cadenza/app-state";
import type { ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { Cell } from "../Cell.tsx";
import { ActionError } from "./ActionError.tsx";
import { RemovePerson } from "./RemovePerson.tsx";
import { RoleField } from "./ShareFields.tsx";

const W = S.shareOriginal;

export function PersonView({
  id,
  person,
  links,
  onPut,
  onChanged,
  onGone,
}: {
  /** The artifact. */
  id: string;
  person: SharedWith;
  links: readonly ShareLink[];
  /** The person as a change of them answered. */
  onPut: (now: SharedWith) => void;
  onChanged: () => void;
  /** They lost access. Includes the new link after a reset; toCopy: its address still has to be shown. */
  onGone: (link?: ShareLink, toCopy?: boolean) => void;
}) {
  const { client } = useServices();
  const [removing, setRemoving] = useState(false);
  // What was pressed shows until the list was read again.
  const [pressed, setPressed] = useState<{ role: ShareRole; of: SharedWith }>();
  const set = useAction(async (role: ShareRole) => {
    setPressed({ role, of: person });
    try {
      const { with: now } = await setSharePerson(client, id, personKey(person), { role });
      onPut(now ?? { ...person, role });
    } catch (e) {
      setPressed(undefined);
      throw e;
    } finally {
      onChanged();
    }
  });
  const role = pressed?.of === person ? pressed.role : person.role;
  const link = linkToRenew(person, links);
  const words = removePersonWords(person, link);
  return (
    <>
      <div className="cell-g">
        {person.state === "in" ? (
          <Cell line="Can open it" more={sharedPersonLine(person, links)} />
        ) : person.person ? (
          <Cell line={W.invited} more={sharedPersonLine(person)} />
        ) : (
          <Cell line={sharedName(person)} more={sharedPersonLine(person, links)} />
        )}
      </div>
      <RoleField label={W.they} role={role} busy={set.busy} onChange={(r) => void set.run(r)} />
      <ActionError error={set.error} />
      <div className="cell-g">
        <Cell danger line={words.row} more={person.state === "in" ? words.line : undefined} onOpen={() => setRemoving(true)} />
      </div>
      {removing && <RemovePerson id={id} person={person} link={link} onDone={onGone} onClose={() => setRemoving(false)} />}
    </>
  );
}
