import { useEffect, useState } from "react";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { Dialog } from "./Dialog.tsx";
import { ServerAddresses } from "./ServerAddresses.tsx";

/** How often the dialog asks for new devices waiting to connect. */
const PENDING_POLL_MS = 2000;

/**
 * Connect a phone or browser (R67): the new device shows a code; this lists
 * the devices waiting with their codes, or takes a typed code, and approves
 * or denies one.
 */
export function ConnectDevice({ onClose, onDone }: { onClose: () => void; onDone: (message: string) => void }) {
  const { client } = useServices();
  const [pending, setPending] = useState<PendingDevice[]>([]);
  const [code, setCode] = useState("");
  useEffect(() => {
    let live = true;
    const load = () =>
      client.call("trusted-device-requests").then(
        (r) => live && setPending(r.requests),
        () => undefined,
      );
    void load();
    const t = setInterval(load, PENDING_POLL_MS);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [client]);
  const approve = useAction(async (c: string) => {
    const d = await client.call("trusted-device-approve", { body: { code: c } });
    onDone(`${d.name} is connected`);
  });
  const deny = useAction(async (c: string, name: string) => {
    await client.call("trusted-device-deny", { body: { code: c } });
    onDone(`Denied. ${name} can't connect`);
  });
  const busy = approve.busy || deny.busy;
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
          <li key={p.id} className="set-cell set-request">
            <span className="set-tx">
              <span className="set-ink">
                <b>{p.name}</b> wants to connect and shows code <b className="mono">{p.code}</b>.
              </span>
            </span>
            <span className="set-actions">
              <button className="btn sm" type="button" disabled={busy} onClick={() => void deny.run(p.code, p.name)}>
                Deny
              </button>
              <button type="button" className="btn pri sm" disabled={busy} onClick={() => void approve.run(p.code)}>
                Approve
              </button>
            </span>
          </li>
        ))}
      </ul>
      <form
        onSubmit={(e) => {
          e.preventDefault();
          if (code.trim()) void approve.run(code.trim());
        }}
      >
        <label>
          Or type the code
          <input className="mono" value={code} onChange={(e) => setCode(e.target.value)} autoComplete="off" />
        </label>
        <button type="submit" className="btn pri sm" disabled={busy || !code.trim()}>
          Approve
        </button>
      </form>
      <ErrorText error={approve.error ?? deny.error} />
    </Dialog>
  );
}
