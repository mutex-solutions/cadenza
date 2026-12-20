import { useState } from "react";
import { ErrorText } from "@cadenza/ui-web";
import { Dialog } from "./Dialog.tsx";
import { PendingDeviceRow } from "./PendingDeviceRow.tsx";
import { ServerAddresses } from "./ServerAddresses.tsx";
import type { PendingDevices } from "./usePendingDevices.ts";

/**
 * Connect a phone or browser: where the new device opens Cadenza, then the
 * devices waiting with their codes (the same list Settings → Clients shows),
 * or a typed code, to approve or deny one.
 */
export function ConnectDevice({ actions, onClose }: { actions: PendingDevices; onClose: () => void }) {
  const [code, setCode] = useState("");
  const { pending, approve, busy, error } = actions;
  return (
    <Dialog title="Connect a phone or browser" onClose={onClose}>
      <ServerAddresses />
      <p className="set-hint">Then check the code the new device shows, and approve it here.</p>
      {pending.length === 0 && (
        <p className="set-hint" role="status">
          Waiting for the new device…
        </p>
      )}
      <ul className="set-cells">
        {pending.map((p) => (
          <PendingDeviceRow key={p.id} request={p} actions={actions} />
        ))}
      </ul>
      <form
        className="set-type-code"
        onSubmit={(e) => {
          e.preventDefault();
          if (code.trim()) void approve.run(code.trim());
        }}
      >
        <label htmlFor="connect-code">Or type the code</label>
        <input id="connect-code" className="field mono" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="off" />
        <button type="submit" className="btn pri sm" disabled={busy || !code.trim()}>
          Approve
        </button>
      </form>
      <ErrorText error={error} />
    </Dialog>
  );
}
