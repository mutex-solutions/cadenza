import { useState, type FormEvent } from "react";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Dialog } from "./ui/Dialog.tsx";

/** Rename one of your artifacts (R5). Agents see the new name the next time they open it. */
export function RenameDialog({
  title,
  onClose,
  onRename,
}: {
  title: string;
  onClose: () => void;
  onRename: (title: string) => Promise<void>;
}) {
  const [value, setValue] = useState(title);
  const save = useAction(onRename);
  const ok = !!value.trim() && value.trim() !== title && !save.busy;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok) void save.run(value.trim());
  };
  return (
    <Dialog title="Rename" onClose={onClose}>
      <form onSubmit={submit}>
        <input
          className="cz-field"
          aria-label="Name"
          value={value}
          maxLength={200}
          data-autofocus
          onChange={(e) => setValue(e.target.value)}
          onFocus={(e) => e.currentTarget.select()}
        />
        <p className="cz-hint">Agents see the new name the next time they open it.</p>
        <ErrorText error={save.error} />
        <button type="submit" className="cz-btn primary wide" disabled={!ok}>
          Save
        </button>
      </form>
    </Dialog>
  );
}
