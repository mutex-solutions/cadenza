/**
 * Over the library of a Local server: a phone or browser waits for your approval, which happens in Settings → Clients.
 * Asked when the library opens and each time you come back to it, as after pressing Connect on the phone.
 */
import { useEffect, useState } from "react";
import type { PendingDevice } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { Link } from "../../app/router.tsx";
import "../signin/signin.css";

export function DeviceWaits() {
  const { client } = useServices();
  const [waiting, setWaiting] = useState<PendingDevice[]>([]);
  useEffect(() => {
    let live = true;
    const show = (list: PendingDevice[]) => live && setWaiting(list);
    // Only owners and admins may ask; for everybody else nothing waits.
    const load = () =>
      client.call("trusted-device-requests").then(
        (r) => show(r.requests),
        () => show([]),
      );
    const back = () => {
      if (!document.hidden) void load();
    };
    client.call("version").then(
      (v) => {
        if (!live || v.mode !== "local") return;
        void load();
        window.addEventListener("focus", back);
        document.addEventListener("visibilitychange", back);
      },
      () => undefined,
    );
    return () => {
      live = false;
      window.removeEventListener("focus", back);
      document.removeEventListener("visibilitychange", back);
    };
  }, [client]);
  const [first] = waiting;
  if (!first) return null;
  return (
    <p className="signin-nudge" role="status">
      <span>{waiting.length === 1 ? `${first.name} waits` : `${waiting.length} devices wait`} for your approval.</span>
      <Link to="/settings/clients">Look at it in Settings → Clients</Link>
    </p>
  );
}
