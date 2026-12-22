// Phones and browsers waiting to connect (Local mode): polled while Settings → Clients is open, with Approve and Deny.
import { useEffect, useState } from "react";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

/** How often Settings asks for new devices waiting to connect. */
const PENDING_POLL_MS = 2000;

export function usePendingDevices(onDone: (message: string, approvedId?: string) => void) {
  const { client } = useServices();
  const [pending, setPending] = useState<PendingDevice[]>([]);
  useEffect(() => {
    let live = true;
    const load = () =>
      !document.hidden &&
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
  const settle = (code: string) => setPending((list) => list.filter((p) => p.code !== code));
  const approve = useAction(async (code: string) => {
    const d = await client.call("trusted-device-approve", { body: { code } });
    settle(code);
    onDone(`${d.name} is approved`, d.id);
  });
  const deny = useAction(async (code: string, name: string) => {
    await client.call("trusted-device-deny", { body: { code } });
    settle(code);
    onDone(`Denied. ${name} can't connect`);
  });
  const clearError = () => {
    approve.setError(null);
    deny.setError(null);
  };
  return { pending, approve, deny, clearError, busy: approve.busy || deny.busy, error: approve.error ?? deny.error };
}

export type PendingDevices = ReturnType<typeof usePendingDevices>;
