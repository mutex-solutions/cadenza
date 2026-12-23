import { agoText } from "@cadenza/app-state";
import type { Device } from "@cadenza/app-transport/api";

/**
 * Whether an open thread should be marked read now: once when it
 * opens, and again whenever the server says it changed, but only while the app
 * is on screen.
 */
export function shouldMarkRead(o: { loaded: boolean; unread: boolean; active: boolean; markedThisOpen: boolean }): boolean {
  return o.loaded && o.active && (o.unread || !o.markedThisOpen);
}

/** One row in the devices list. */
export interface DeviceRow {
  id: string;
  name: string;
  detail: string;
  thisPhone: boolean;
}

/** The server's devices, with this phone marked (by the id saved when it registered). */
export function deviceRows(devices: Device[], thisId: string | null, now: number = Date.now()): DeviceRow[] {
  return devices.map((d) => ({
    id: d.id,
    name: d.name || d.provider,
    detail: `${providerLabel(d.provider)} · added ${agoText(d.created_at, now)} · ${
      d.last_ok_at ? `last delivered ${agoText(d.last_ok_at, now)}` : "nothing delivered yet"
    }`,
    thisPhone: d.id === thisId,
  }));
}

function providerLabel(p: string): string {
  if (p === "webpush") return "Browser";
  if (p === "expo" || p === "fcm" || p === "relay") return "Phone app";
  return p;
}
