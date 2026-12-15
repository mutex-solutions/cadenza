import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Dialog } from "./ui/Dialog.tsx";

/** Delete one of your artifacts (R5, ADR-0017): it goes for you, and every agent's access to it goes. */
export function DeleteDialog({ title, onClose, onDelete }: { title: string; onClose: () => void; onDelete: () => Promise<void> }) {
  const del = useAction(onDelete);
  return (
    <Dialog title={`Delete “${title}”?`} onClose={onClose}>
      <p className="cz-hint">
        It's removed for you and access is removed for every agent. Copies agents already downloaded stay on their machines.
      </p>
      <ErrorText error={del.error} />
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={onClose} data-autofocus>
          Keep it
        </button>
        <button type="button" className="cz-btn danger" onClick={() => void del.run()} disabled={del.busy}>
          Delete
        </button>
      </div>
    </Dialog>
  );
}
