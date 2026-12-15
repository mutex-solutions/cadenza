import { useState, type FormEvent } from "react";
import { codeComplete, pairFromLink, type SettingsStore } from "@cadenza/app-state";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { Dialog } from "./Dialog.tsx";
import type { Say } from "./Notice.tsx";

/**
 * Pair a machine: the code `cadenza login` shows, and a name. Opened from the
 * link that command prints (?pair=KQ7-4XM&name=vm-03), both are filled in and
 * approving is the one thing left to do.
 */
export function PairDialog({ store, say, onClose }: { store: SettingsStore; say: Say; onClose: () => void }) {
  const [fromLink] = useState(() => pairFromLink(window.location.search));
  const [code, setCode] = useState(fromLink.code);
  const [name, setName] = useState(fromLink.name);
  const pair = useAction(async () => {
    const out = await store.pair(code, name);
    if (fromLink.code) window.history.replaceState(null, "", window.location.pathname);
    say(`${out.name} is paired. "cadenza login" on that machine finishes by itself.`);
    onClose();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void pair.run();
  };
  return (
    <Dialog title="Pair a machine" onClose={onClose}>
      <form onSubmit={submit} className="set-form">
        <p className="set-hint">
          {fromLink.code ? (
            "A machine is waiting for your approval. Check the code matches the one in its terminal, then press Approve."
          ) : (
            <>
              On the machine, run <code className="mono">cadenza login</code>. Enter the code it shows.
            </>
          )}
        </p>
        <label htmlFor="pair-code">Code</label>
        <input
          id="pair-code"
          type="text"
          className="mono set-code"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          value={code}
          onChange={(e) => setCode(e.target.value)}
          placeholder="KQ7-4XM"
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog opened to type this code
          autoFocus={!fromLink.code}
        />
        <label htmlFor="pair-name">Name</label>
        <input id="pair-name" type="text" value={name} onChange={(e) => setName(e.target.value)} placeholder="vm-03" />
        <ErrorText error={pair.error} />
        <button
          className="primary"
          type="submit"
          // eslint-disable-next-line jsx-a11y/no-autofocus -- opened from an approve link, approving is the one thing to do
          autoFocus={!!fromLink.code}
          disabled={pair.busy || !codeComplete(code) || !name.trim()}
        >
          Approve
        </button>
      </form>
    </Dialog>
  );
}
