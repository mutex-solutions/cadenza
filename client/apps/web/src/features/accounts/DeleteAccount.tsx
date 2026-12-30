import { useState } from "react";
import { needsFreshSignIn, signInAgain } from "@cadenza/app-state";
import type { Me } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { useLost } from "../../app/useAskSignOut.tsx";
import { useExportDownload } from "./useExportDownload.ts";

/**
 * Settings → Data's "Delete account": type your email to confirm. The server wants a sign-in from the last
 * 10 minutes; when it is older, the dialog offers Sign in again. It refuses while an export runs, so the button waits for one.
 */
export function DeleteAccount({
  me,
  onDeleted,
  go = (url) => location.assign(url),
}: {
  me: Me;
  /** Runs after the server deleted the account: sign out here. */
  onDeleted: () => void;
  /** Leaves for the sign-in page; tests pass a spy. */
  go?: (url: string) => void;
}) {
  const { client } = useServices();
  const download = useExportDownload();
  const [open, setOpen] = useState(false);
  const [typed, setTyped] = useState("");
  const [stale, setStale] = useState(false);
  // Words not sent yet are in no export.
  const waiting = useLost("Deleting your account");
  const want = me.email || me.owner_id;
  const ok = typed.trim().toLowerCase() === want.toLowerCase();
  const remove = useAction(async () => {
    waiting.check();
    setStale(false);
    try {
      await client.call("account-delete", { body: { confirm: typed.trim() } });
    } catch (e) {
      setStale(needsFreshSignIn(e));
      throw e;
    }
    setOpen(false);
    onDeleted();
  });
  const close = () => {
    if (remove.busy) return;
    setOpen(false);
    setTyped("");
    setStale(false);
    remove.setError(null);
  };
  return (
    <>
      <button
        type="button"
        className="set-cell"
        onClick={() => {
          waiting.look();
          setOpen(true);
        }}
      >
        <span className="set-tx">
          <span className="set-danger">Delete account</span>
        </span>
      </button>
      {open && (
        <Dialog title="Delete account?" onClose={close}>
          <p className="dlg-hint">
            This deletes everything in your account: artifacts, files, devices, access you gave and contacts. Agents lose access right away.
          </p>
          {waiting.lost && <p className="dlg-hint">{waiting.lost}</p>}
          <a className="btn block" href={download.href} onClick={download.onClick} download>
            Export everything first
          </a>
          {download.note && (
            <p className="dlg-hint" role="status">
              {download.note}
              {download.running && " You can delete the account when the export has ended."}
            </p>
          )}
          <TextField
            label={`Type ${want} to confirm`}
            value={typed}
            onChange={(e) => setTyped(e.target.value)}
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
          />
          <ErrorText error={remove.error} />
          {stale && (
            <p className="dlg-hint">
              Deleting your account needs a sign-in from the last 10 minutes.{" "}
              <Button variant="link" onClick={() => void signInAgain(client, go, "/settings/data")}>
                Sign in again
              </Button>
            </p>
          )}
          <div className="dlg-actions">
            <Button disabled={remove.busy} onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={!ok || download.running} busy={remove.busy} onClick={() => void remove.run()}>
              Delete account
            </Button>
          </div>
        </Dialog>
      )}
    </>
  );
}
