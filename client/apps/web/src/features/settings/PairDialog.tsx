import { useState, type FormEvent } from "react";
import { codeComplete, pairFromLink, type SettingsStore } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { SpokenCode } from "../../app/SpokenCode.tsx";
import { Dialog } from "./Dialog.tsx";
import { DiscoverPairings } from "./DiscoverPairings.tsx";
import { LoginSteps } from "./LoginSteps.tsx";
import type { Say } from "./Notice.tsx";

/**
 * Pair a CLI: the code `cadenza login` shows, and the computer's name, both filled in from its link (?pair=KQ7-4XM&name=vm-03).
 * Anyone can send such a link, so then only a press on Approve pairs: no field has the focus, and Enter in one does nothing.
 */
export function PairDialog({ store, say, onClose }: { store: SettingsStore; say: Say; onClose: () => void }) {
  const [fromLink] = useState(() => pairFromLink(window.location.search));
  const [code, setCode] = useState(fromLink.code);
  const [name, setName] = useState(fromLink.name);
  const pair = useAction(async (pairCode: string, pairName: string) => {
    const out = await store.pair(pairCode, pairName);
    if (window.location.search) window.history.replaceState(null, "", window.location.pathname);
    say(`${out.name} is paired. "cadenza login" on that computer finishes automatically.`);
    onClose();
  });
  const approve = () => void pair.run(code, name);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (!fromLink.code) approve();
  };
  return (
    <Dialog title="Pair a CLI" onClose={onClose}>
      {!fromLink.code && <LoginSteps />}
      <DiscoverPairings store={store} busy={pair.busy} onApprove={(c, n) => void pair.run(c, n)} />
      <form onSubmit={submit} className="set-form">
        <p className="set-hint">
          {fromLink.code ? (
            <>
              A link asks you to pair a CLI. Approve only if you ran <code className="mono">cadenza login</code> on that computer yourself
              and its terminal shows this code.
            </>
          ) : (
            <>Enter the code and the computer name the CLI shows.</>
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
          // eslint-disable-next-line jsx-a11y/no-autofocus -- the dialog opened to type this code
          autoFocus={!fromLink.code}
        />
        <label htmlFor="pair-name">Computer name</label>
        <input className="field" id="pair-name" type="text" value={name} onChange={(e) => setName(e.target.value)} placeholder="vm-03" />
        {fromLink.code && (
          <dl className="set-details" aria-label="CLI details">
            <dt>Code in the link</dt>
            <dd>
              <SpokenCode className="mono" code={fromLink.code} />
            </dd>
            <dt>Computer name in the link</dt>
            <dd>{fromLink.name || "none"}</dd>
          </dl>
        )}
        <ErrorText error={pair.error} />
        <button
          className="btn pri sm"
          type={fromLink.code ? "button" : "submit"}
          onClick={fromLink.code ? approve : undefined}
          disabled={pair.busy || !codeComplete(code) || !name.trim()}
        >
          Approve
        </button>
      </form>
    </Dialog>
  );
}
