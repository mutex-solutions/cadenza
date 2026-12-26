/** Asks before somebody is out, and offers to reset the link they used in the same step. */
import { useState } from "react";
import { personKey, removePersonWords, setSharePerson, sharedName } from "@cadenza/app-state";
import type { ShareLink, SharedWith } from "@cadenza/app-transport/api";
import { Confirm, SwitchRow } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";

export function RemovePerson({
  id,
  person,
  link,
  onDone,
  onClose,
}: {
  id: string;
  person: SharedWith;
  link?: ShareLink;
  onDone: (link?: ShareLink) => void;
  onClose: () => void;
}) {
  const { client, toaster } = useServices();
  // Read once: what is asked stays as it is while the list is read again.
  const [words] = useState(() => removePersonWords(person, link));
  // A used link is of no use to anybody without it; one for several people others may still be holding.
  const [renew, setRenew] = useState(!!link?.one_person);
  return (
    <Confirm
      title={words.title}
      confirmLabel={words.action}
      danger
      onConfirm={async () => {
        const { link: renewed } = await setSharePerson(client, id, personKey(person), {
          removed: true,
          ...(words.renew && renew ? { renew_link: true } : {}),
        });
        toaster.show(words.done);
        onDone(renewed);
      }}
      onClose={onClose}
    >
      <p className="share-remove">{words.line || sharedName(person)}</p>
      {words.note && <p>{words.note}</p>}
      {words.renew && (
        <div className="share-dlg share-renew">
          <div className="cell-g">
            <SwitchRow label={words.renew.title} hint={words.renew.line} on={renew} onToggle={() => setRenew(!renew)} />
          </div>
        </div>
      )}
    </Confirm>
  );
}
