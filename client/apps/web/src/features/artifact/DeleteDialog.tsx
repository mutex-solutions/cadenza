import { useEffect, useId, useState } from "react";
import { DELETE_TEXT, deleteMessage, whenServerSays } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Dialog } from "./ui/Dialog.tsx";

/** Delete one of your artifacts: it goes for you and for every agent, and its copies go too when you say so and the server can do it. */
export function DeleteDialog({
  title,
  people = 0,
  links = 0,
  onClose,
  onDelete,
}: {
  title: string;
  /** People who can open it, the owner not counted, and its working share links. */
  people?: number;
  links?: number;
  onClose: () => void;
  onDelete: (withCopies: boolean) => Promise<void>;
}) {
  const del = useAction(onDelete);
  const [withCopies, setWithCopies] = useState(false);
  const box = useId();
  const { client } = useServices();
  const [canCopies, setCanCopies] = useState<boolean>();
  useEffect(() => whenServerSays(client, "delete-with-copies", setCanCopies), [client]);
  return (
    <Dialog title={`Delete “${title}”?`} onClose={onClose}>
      <p className="cz-hint">{deleteMessage(canCopies, people, links)}</p>
      {canCopies === false ? null : (
        <div className="check-row">
          <input
            id={box}
            type="checkbox"
            checked={withCopies}
            onChange={(e) => setWithCopies(e.target.checked)}
            disabled={del.busy || !canCopies}
            aria-describedby={`${box}-hint`}
          />
          <span>
            <label htmlFor={box}>{DELETE_TEXT.copies}</label>
            <small id={`${box}-hint`} className="cz-check-hint">
              {DELETE_TEXT.copiesHint}
            </small>
          </span>
        </div>
      )}
      <ErrorText error={del.error} />
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={onClose} data-autofocus>
          Keep it
        </button>
        <button type="button" className="cz-btn danger" onClick={() => void del.run(withCopies)} disabled={del.busy}>
          Delete
        </button>
      </div>
    </Dialog>
  );
}
