import { expect, it } from "vitest";
import type { NotificationEntry } from "@cadenza/app-transport/api";
import { lastFailure } from "./deviceFailure.ts";

const NOW = 1_800_000_000_000;
const device = { id: "d_1", provider: "webpush", name: "Chrome on Linux", created_at: 1, last_ok_at: 0 };
const entry = (status: string, error?: string, extra: Partial<NotificationEntry> = {}): NotificationEntry => ({
  id: "n_1",
  device: "d_1",
  provider: "webpush",
  title: "t",
  body: "",
  status,
  error,
  created_at: NOW - 180_000,
  ...extra,
});
const why = (error: string) => lastFailure(device, [entry("failed", error)], NOW);

it("says in plain words why the last notification to a device failed", () => {
  expect(why('web push endpoint host "jmt17.google.com" is not a known push service (fix: subscribe from a browser)')).toBe(
    "Last one failed 3 min ago. This server doesn't send to this browser's push service. Use Chrome, Firefox, Safari or Edge.",
  );
  expect(why("push relay answered 503: busy")).toBe("Last one failed 3 min ago. The push service had a problem of its own.");
  expect(why("web push service answered 429: slow down")).toMatch(/too busy\.$/);
  expect(why("web push service answered 403: bad key")).toMatch(/refused it\. Turn notifications off and on again on that device\.$/);
  expect(why('web push send failed: Post "https://fcm.googleapis.com/x": dial tcp: i/o timeout')).toMatch(
    /couldn't reach the push service\.$/,
  );
  expect(why("push relay unreachable: EOF")).toMatch(/couldn't reach the push service\.$/);
  expect(why("too many notifications in one minute; the rest of this minute's were not sent")).toMatch(
    /Too many notifications came in one minute\.$/,
  );
  expect(why("web push send failed: illegal base64 data")).toMatch(/It couldn't be delivered\.$/);
});

it("says nothing of a failure once something got through, or of another device's", () => {
  expect(lastFailure(device, [entry("sent"), entry("failed", "push relay answered 503")], NOW)).toBeUndefined();
  expect(lastFailure({ ...device, last_ok_at: NOW }, [entry("failed", "push relay answered 503")], NOW)).toBeUndefined();
  expect(lastFailure(device, [entry("failed", "x", { device: "d_2" })], NOW)).toBeUndefined();
  expect(lastFailure(device, [], NOW)).toBeUndefined();
});
