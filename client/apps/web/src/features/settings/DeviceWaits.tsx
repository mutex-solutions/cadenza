/**
 * Over the library of a Local server: a phone or browser waits for your approval, which happens in Settings → Clients.
 * Asked when the library opens and each time you come back to it, as after pressing Connect on the phone.
 */
import { useEffect, useState } from "react";
import { readVersion } from "@cadenza/app-state";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useLatest } from "../../app/useLatest.ts";
import { Link } from "../../app/router.tsx";
import "../signin/signin.css";

export function DeviceWaits({ known }: { /** The answer, when they were asked for just now. */ known?: PendingDevice[] }) {
  const { client } = useServices();
  const [waiting, setWaiting] = useState<PendingDevice[]>(known ?? []);
  const [asked] = useState(!!known);
  const begin = useLatest();
  useEffect(() => {
    let local: boolean | undefined; // unknown until the server said its mode
    const load = async () => {
      const latest = begin();
      try {
        local ??= (await readVersion(client)).mode === "local";
        if (!local || !latest()) return;
        const { requests } = await client.call("trusted-device-requests");
        if (latest()) setWaiting(requests);
      } catch {
        // Only owners and admins may ask; for everybody else nothing waits.
        if (latest()) setWaiting([]);
      }
    };
    const back = () => {
      if (!document.hidden) void load();
    };
    if (!asked) void load();
    window.addEventListener("focus", back);
    document.addEventListener("visibilitychange", back);
    return () => {
      begin(); // an answer still on its way is no longer the latest
      window.removeEventListener("focus", back);
      document.removeEventListener("visibilitychange", back);
    };
  }, [client, begin, asked]);
  const [first] = waiting;
  if (!first) return null;
  return (
    <p className="signin-nudge device-waits" role="status">
      <span>{waiting.length === 1 ? `${first.name} is waiting` : `${waiting.length} devices are waiting`} for your approval.</span>
      <Link to="/settings/clients">Open Settings → Clients</Link>
    </p>
  );
}
