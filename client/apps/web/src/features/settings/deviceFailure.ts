import { agoText } from "@cadenza/app-state";
import type { Device, NotificationEntry } from "@cadenza/app-transport/api";

/** What the server wrote down about a failed send, and what it means to somebody who only wants their notifications. */
const REASONS: [RegExp, string][] = [
  [/not a known push service/, "This server doesn't send to this browser's push service. Use Chrome, Firefox, Safari or Edge."],
  [/too many notifications/, "Too many notifications came in one minute."],
  [/(answered|returned) 429/, "The push service was too busy."],
  [/(answered|returned) 5\d\d/, "The push service had a problem of its own."],
  [/(answered|returned) \d{3}|rejected/, "The push service refused it. Turn notifications off and on again on that device."],
  [/unreachable|deadline exceeded|interrupted|Post "/, "This server couldn't reach the push service."],
];

/** Why nothing arrives on a device: its last notification, when that failed and nothing got through since. */
export function lastFailure(device: Device, log: readonly NotificationEntry[], now: number = Date.now()): string | undefined {
  // Newest first. A held one waits for the end of quiet hours and is of no device yet.
  const last = log.find((n) => n.device === device.id);
  if (last?.status !== "failed" || last.created_at < device.last_ok_at) return undefined;
  const why = REASONS.find(([said]) => said.test(last.error ?? ""))?.[1] ?? "It couldn't be delivered.";
  return `Last one failed ${agoText(last.created_at, now)}. ${why}`;
}
