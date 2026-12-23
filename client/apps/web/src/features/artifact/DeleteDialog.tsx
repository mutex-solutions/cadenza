import { useId, useState } from "react";
import { DELETE_TEXT } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./ui/Dialog.tsx";

/** Delete one of your artifacts: it goes for you and for every agent, and its copies go too when you say so. */
export function DeleteDialog({
  title,
  onClose,
  onDelete,
}: {
  title: string;
  onClose: () => void;
  onDelete: (withCopies: boolean) => Promise<void>;
}) {
  const del = useAction(onDelete);
  const [withCopies, setWithCopies] = useState(false);
  const box = useId();
  return (
    <Dialog title={`Delete “${title}”?`} onClose={onClose}>
      <p className="cz-hint">{DELETE_TEXT.message}</p>
      <div className="check-row">
        <input
          id={box}
          type="checkbox"
          checked={withCopies}
          onChange={(e) => setWithCopies(e.target.checked)}
          disabled={del.busy}
          aria-describedby={`${box}-hint`}
        />
        <span>
          <label htmlFor={box}>{DELETE_TEXT.copies}</label>
          <small id={`${box}-hint`} className="cz-check-hint">
            {DELETE_TEXT.copiesHint}
          </small>
        </span>
      </div>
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
