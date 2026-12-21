// Approve a phone or browser into your own account: type the code it shows, check what asked, then approve or deny.
import { useState, type FormEvent } from "react";
import { pendingDetail } from "@cadenza/app-state";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { Button, Dialog, ErrorText, TextField, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function ApproveDevice({ onClose, onDone }: { onClose: () => void; onDone: (message: string) => void }) {
  const { client } = useServices();
  const [code, setCode] = useState("");
  const [found, setFound] = useState<PendingDevice | null>(null);
  const look = useAction(async () => setFound(await client.call("trusted-device-lookup", { body: { code: code.trim() } })));
  const approve = useAction(async (p: PendingDevice) => {
    await client.call("trusted-device-approve", { body: { code: p.code } });
    onDone(`${p.name} is signed in to your account`);
  });
  const deny = useAction(async (p: PendingDevice) => {
    await client.call("trusted-device-deny", { body: { code: p.code } });
    onDone(`Denied. ${p.name} can't sign in`);
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (code.trim()) void look.run();
  };
  if (found) {
    const busy = approve.busy || deny.busy;
    return (
      <Dialog title="Approve this device?" onClose={onClose}>
        <p className="dlg-hint">
          <b className="set-wrap">{found.name}</b> wants to sign in to your account.
        </p>
        <p className="dlg-hint">{pendingDetail(found)}</p>
        <p className="dlg-hint">
          Shows code <b className="mono set-req-code">{found.code}</b>
        </p>
        <p className="dlg-hint">Approve only a device you are setting up yourself: it gets the same access you have.</p>
        <ErrorText error={approve.error ?? deny.error} />
        <div className="dlg-actions">
          <Button disabled={busy} onClick={() => void deny.run(found)}>
            Deny
          </Button>
          <Button variant="pri" disabled={busy} busy={approve.busy} onClick={() => void approve.run(found)}>
            Approve
          </Button>
        </div>
      </Dialog>
    );
  }
  return (
    <Dialog title="Approve a phone or browser" onClose={onClose}>
      <p className="dlg-hint">
        On the new phone or browser, open Cadenza, choose this server and "Use a code from a signed-in device". It shows a code.
      </p>
      <form className="form" onSubmit={submit} noValidate>
        <TextField
          id="approve-code"
          label="Code on the new device"
          mono
          autoComplete="off"
          autoCapitalize="characters"
          placeholder="KQ7-4XM"
          value={code}
          onChange={(e) => setCode(e.target.value)}
        />
        <ErrorText error={look.error} />
        <div className="dlg-actions">
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="pri" type="submit" busy={look.busy} disabled={!code.trim()}>
            Continue
          </Button>
        </div>
      </form>
    </Dialog>
  );
}
