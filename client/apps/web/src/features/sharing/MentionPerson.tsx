/** A name in the text opens the same role and removal controls as Share. */
import { roleLabel, sharedName } from "@cadenza/app-state";
import type { SharedWith, ShareLink } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Dialog } from "@cadenza/ui-web";
import { Cell } from "./Cell.tsx";
import { PersonView } from "./original/PersonView.tsx";

export function MentionPerson({
  id,
  person,
  links,
  refresh,
  onClose,
}: {
  id: string;
  person: SharedWith;
  links?: ShareLink[];
  refresh: () => void;
  onClose: () => void;
}) {
  const name = sharedName(person);
  return (
    <Dialog className="share-dlg share-sheet" title={name} onClose={onClose}>
      {person.state === "invited" && <p className="fld-h">{S.shareOriginal.invitedHint}</p>}
      {links && person.person?.id ? (
        <PersonView
          id={id}
          person={person}
          links={links}
          onChanged={refresh}
          onPut={() => onClose()}
          onGone={() => {
            refresh();
            onClose();
          }}
        />
      ) : (
        <div className="cell-g">
          <Cell line={`@${person.person?.handle}`} more={person.role === "owner" ? "Owner" : roleLabel(person.role)} />
        </div>
      )}
    </Dialog>
  );
}
