import { useState, type FormEvent } from "react";
import type { SettingsStore } from "@cadenza/app-state";
import type { Machine } from "@cadenza/app-transport/api";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";

/** The machine's name, with Rename. */
export function RenameMachine({ machine: m, store, say }: { machine: Machine; store: SettingsStore; say: Say }) {
  const [editing, setEditing] = useState(false);
  const [name, setName] = useState(m.name);
  const rename = useAction(async () => {
    await store.renameMachine(m.id, name);
    setEditing(false);
    say(`Renamed to ${name.trim()}`);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void rename.run();
  };
  if (!editing) {
    return (
      <p className="set-hint set-row">
        <span>Name: {m.name}</span>
        <button type="button" className="set-link" onClick={() => setEditing(true)}>
          Rename
        </button>
      </p>
    );
  }
  return (
    <form className="set-row" onSubmit={submit}>
      <label htmlFor={`rename-${m.id}`} className="sr-only">
        New name for {m.name}
      </label>
      <input
        id={`rename-${m.id}`}
        type="text"
        value={name}
        onChange={(e) => setName(e.target.value)}
        // eslint-disable-next-line jsx-a11y/no-autofocus -- the person just asked to rename this machine
        autoFocus
      />
      <button className="primary" type="submit" disabled={rename.busy || !name.trim()}>
        Save
      </button>
      <button type="button" onClick={() => setEditing(false)}>
        Cancel
      </button>
      <ErrorText error={rename.error} />
    </form>
  );
}
