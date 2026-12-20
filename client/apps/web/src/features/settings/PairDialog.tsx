import { useState, type FormEvent } from "react";
import { codeComplete, pairFromLink, type SettingsStore } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./Dialog.tsx";
import { DiscoverPairings } from "./DiscoverPairings.tsx";
import type { Say } from "./Notice.tsx";

/**
 * Pair a CLI: the code `cadenza login` shows, and the computer's name. Opened
 * from the link that command prints (?pair=KQ7-4XM&name=vm-03), both are
 * filled in and shown for checking against the terminal; Approve is never
 * focused, because anyone can send such a link and one Enter would pair their
 * computer. CLIs waiting on this network are listed above the form and still
 * need a click.
 */
export function PairDialog({ store, say, onClose }: { store: SettingsStore; say: Say; onClose: () => void }) {
  const [fromLink] = useState(() => pairFromLink(window.location.search));
  const [code, setCode] = useState(fromLink.code);
  const [name, setName] = useState(fromLink.name);
  const pair = useAction(async (pairCode: string, pairName: string) => {
    const out = await store.pair(pairCode, pairName);
    if (window.location.search) window.history.replaceState(null, "", window.location.pathname);
    say(`${out.name} is paired. "cadenza login" on that computer finishes by itself.`);
    onClose();
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    void pair.run(code, name);
  };
  return (
    <Dialog title="Pair a CLI" onClose={onClose}>
      <DiscoverPairings store={store} busy={pair.busy} onApprove={(c, n) => void pair.run(c, n)} />
      <form onSubmit={submit} className="set-form">
        <p className="set-hint">
          {fromLink.code ? (
            <>
              A link asks you to pair a CLI. Approve only if you ran <code className="mono">cadenza login</code> on that computer yourself
              and its terminal shows this code.
            </>
          ) : (
            <>
              On your computer, run <code className="mono">cadenza login</code>. Enter the code it shows.
            </>
          )}
        </p>
        <label htmlFor="pair-code">Code</label>
        <input
          id="pair-code"
          type="text"
          className="field mono set-code"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          value={code}
          onChange={(e) => setCode(e.target.value)}
          placeholder="KQ7-4XM"
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog opened to type or check this code
          autoFocus
        />
        <label htmlFor="pair-name">Computer name</label>
        <input className="field" id="pair-name" type="text" value={name} onChange={(e) => setName(e.target.value)} placeholder="vm-03" />
        {fromLink.code && (
          <dl className="set-details" aria-label="CLI details">
            <dt>Code in the link</dt>
            <dd className="mono">{fromLink.code}</dd>
            <dt>Computer name in the link</dt>
            <dd>{fromLink.name || "none"}</dd>
          </dl>
        )}
        <ErrorText error={pair.error} />
        <button className="btn pri sm" type="submit" disabled={pair.busy || !codeComplete(code) || !name.trim()}>
          Approve
        </button>
      </form>
    </Dialog>
  );
}
