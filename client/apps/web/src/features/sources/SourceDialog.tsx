// A source's device-local name, server mode and account actions.
import { useState } from "react";
import { forgetSource } from "@cadenza/app-state";
import { Button, Confirm, Dialog, TextField, useOpeningClick } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useAskSignOut, useLost } from "../../app/useAskSignOut.tsx";
import type { SourceStatus } from "./sourceModel.ts";
import { modeName, statusWord } from "./wording.ts";
import "./registry.ts";

interface Props {
  id: string;
  host: string;
  name: string;
  mode?: string;
  status: SourceStatus;
  onClose: () => void;
}

export function SourceDialog({ id, host, name, mode, status, onClose }: Props) {
  const { sources, toaster, homeLibrary, recent } = useServices();
  const [value, setValue] = useState(name);
  const [error, setError] = useState<string>();
  const [confirm, setConfirm] = useState(false);
  const signOut = useAskSignOut(() => sources.full.signOut(id).then(() => toaster.show(`Signed out of ${name}`)), { source: id, name });
  const removing = useLost("Removing it", id);
  const local = id === "home";
  const out = status === "signed-out";
  useOpeningClick(out); // Sign out becomes Sign in again
  const library = local ? homeLibrary : sources.scope(id)?.library;
  const machines = library?.getState().counts?.clients.filter((m) => m.key.startsWith("m:"));
  if (signOut.question) return signOut.question;
  if (confirm)
    return (
      <Confirm
        title={`Remove ${host} from this device?`}
        confirmLabel="Remove"
        danger
        onClose={() => setConfirm(false)}
        onConfirm={async () => {
          removing.check();
          await sources.full.remove(id);
          forgetSource(recent, id);
          toaster.show(`Removed ${name} from this device`);
          onClose();
        }}
      >
        This signs you out of {host} here. Nothing on the server changes. CLIs paired there keep working. {removing.lost}
      </Confirm>
    );
  return (
    <Dialog title={name} onClose={onClose}>
      <form
        className="set-row"
        onSubmit={(e) => {
          e.preventDefault();
          const message = sources.full.rename(id, value);
          setError(message);
          if (!message) toaster.show(`Renamed to ${value.trim()}`);
        }}
      >
        <TextField
          label="Name"
          value={value}
          autoComplete="off"
          spellCheck={false}
          error={error}
          onChange={(e) => {
            setValue(e.target.value);
            setError(undefined);
          }}
        />
        <Button type="submit" disabled={!value.trim() || value.trim() === name}>
          Rename
        </Button>
      </form>
      <p className="set-hint">Short. Shown in the library when you have several sources.</p>
      <div className="set-cells">
        <div className="set-cell">
          <span className="set-tx">
            Address<small className="mono">{host}</small>
          </span>
        </div>
        <div className="set-cell">
          <span className="set-tx">
            Mode<small>{modeName(mode) || "Unknown"}</small>
          </span>
        </div>
        {!local && (
          <div className="set-cell">
            <span className="set-tx">
              {statusWord(status) || "Signed in"}
              {out && <small>Sign in to see what's on it</small>}
            </span>
            {out ? (
              <Button variant="link" onClick={() => void sources.full.signIn(id)}>
                Sign in again
              </Button>
            ) : (
              <Button variant="link" onClick={signOut.ask}>
                Sign out
              </Button>
            )}
          </div>
        )}
      </div>
      {machines && (
        <div>
          <h3 className="set-lbl">CLIs</h3>
          <div className="set-cells">
            {machines.length ? (
              machines.map((m) => (
                <div className="set-cell mono" key={m.key}>
                  {m.name ?? m.key.slice(2)}
                </div>
              ))
            ) : (
              <div className="set-cell">None paired</div>
            )}
          </div>
        </div>
      )}
      {!local && (
        <Button
          variant="link-danger"
          onClick={() => {
            removing.look();
            setConfirm(true);
          }}
        >
          Remove from this device
        </Button>
      )}
    </Dialog>
  );
}
