/** Change, before somebody is let in: the choices for people and for the next link. */
import { useState } from "react";
import type { ShareChoices } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { Button, Dialog } from "@cadenza/ui-web";
import { ShareFields } from "./ShareFields.tsx";

export function ChangeChoices({
  choices,
  onDone,
  onClose,
}: {
  choices: ShareChoices;
  onDone: (c: ShareChoices) => void;
  onClose: () => void;
}) {
  const [c, setC] = useState(choices);
  return (
    <Dialog className="share-dlg" title={S.shareOriginal.changeTitle} onClose={onClose}>
      <ShareFields value={c} onChange={setC} />
      <div className="dlg-actions">
        <Button
          variant="pri"
          onClick={() => {
            onDone({ ...c, name: c.name.trim() });
            onClose();
          }}
        >
          {S.shareOriginal.done}
        </Button>
      </div>
    </Dialog>
  );
}
