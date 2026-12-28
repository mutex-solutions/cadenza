import { PlainError } from "@cadenza/app-transport";
import { useCallback, useEffect, useState } from "react";
import type { Device, NotificationEntry } from "@cadenza/app-transport/api";
import { ErrorText, Switch, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { disablePush, enablePush, forgetDeviceId, pushSupport, savedDeviceId } from "./push.ts";
import { lastFailure } from "./deviceFailure.ts";
import { DeviceRow } from "./DeviceRow.tsx";
import type { Say } from "./Notice.tsx";
import { NotificationPrefs } from "./NotificationPrefs.tsx";

const SUPPORT_NOTES = {
  "ios-needs-install":
    "On iPhone, first add Cadenza to your Home Screen (Share, then Add to Home Screen), and open it from there. Then turn notifications on.",
  unsupported: "This browser can't show notifications from Cadenza.",
  supported: "",
};

/** Settings → Notifications: browser notifications on or off, the devices that get them, and a test. */
export function NotificationsSection({ say }: { say: Say }) {
  const { client } = useServices();
  const support = pushSupport();
  const [deviceId, setDeviceId] = useState<string | null>(savedDeviceId());
  const [devices, setDevices] = useState<Device[]>([]);
  const [log, setLog] = useState<NotificationEntry[]>([]);
  const [loadError, setLoadError] = useState<unknown>(null);

  // The server's device list is the truth; the saved id only says which one is this browser.
  const load = useCallback(() => {
    setLoadError(null);
    client
      .call("devices")
      .then((r) => {
        setDevices(r.devices);
        const mine = savedDeviceId();
        if (mine && !r.devices.some((d) => d.id === mine)) {
          forgetDeviceId();
          setDeviceId(null);
        }
      })
      .catch((e: unknown) => setLoadError(e));
    // It only adds why something failed: without it the list still shows.
    client.call("notifications").then(
      (r) => setLog(r.items),
      () => undefined,
    );
  }, [client]);
  useEffect(load, [load]);

  const toggle = useAction(async () => {
    if (deviceId) {
      await disablePush(client);
      setDeviceId(null);
      say("Notifications are off for this browser");
    } else {
      setDeviceId(await enablePush(client));
      say("Notifications are on for this browser");
    }
    load();
  });
  const test = useAction(async () => {
    // With no device to send to, say what to do first instead of asking the server for nothing.
    if (!loadError && devices.length === 0) {
      throw new PlainError("No device has notifications on yet. Turn them on first, in this browser or in the phone app.");
    }
    // What the test did shows beside each device, also when none got it.
    await client.call("notification-test").finally(load);
    say(
      deviceId
        ? "Sent to at least one device. Check this browser for the alert."
        : "Sent to your other devices. This browser has notifications off.",
    );
  });

  return (
    <section className="set-section" aria-labelledby="set-notifications">
      <h2 id="set-notifications" className="set-lbl">
        Notifications
      </h2>
      {SUPPORT_NOTES[support] && <p className="set-note">{SUPPORT_NOTES[support]}</p>}
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            Browser notifications
            <small>The tab title also shows how many things need you, like (2) Cadenza.</small>
          </span>
          <Switch
            on={!!deviceId}
            label="Browser notifications"
            onToggle={() => void toggle.run()}
            disabled={support !== "supported" || toggle.busy}
          />
        </li>
        {devices.map((d) => (
          <DeviceRow key={d.id} device={d} mine={d.id === deviceId} failure={lastFailure(d, log)} onRemoved={load} say={say} />
        ))}
        <li>
          <button type="button" className="set-cell set-add" disabled={test.busy} onClick={() => void test.run()}>
            Test all devices
          </button>
        </li>
      </ul>
      <ErrorText error={toggle.error ?? test.error ?? loadError} onRetry={loadError ? load : undefined} />
      <NotificationPrefs say={say} />
    </section>
  );
}
