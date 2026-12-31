import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { deviceKind } from "./deviceKind.ts";
import {
  changeNotificationSettings,
  DEFAULT_NOTIFICATION_SETTINGS as D,
  KIND_SWITCHES,
  quietLine,
  quietTimeError,
  saveNotificationChanges,
  settingsToast,
  timesLeft,
  withQuietHours,
} from "./preferences.ts";
import { withShows } from "./shows.ts";
import { relayDeviceToken, relayHandleRequest, relayNotification, relayProbeUrl } from "./relay.ts";

describe("notification settings", () => {
  it("says that the OK switch also covers work an agent posts", () => {
    const review = KIND_SWITCHES.find((k) => k.key === "review");
    expect(review && "note" in review && review.note).toBe("Also when an agent posts work for you to look at, or changes your note.");
  });

  it("names each kind in a few words, and whole for a screen reader", () => {
    expect(KIND_SWITCHES.map((k) => k.label)).toEqual(KIND_SWITCHES.map((k) => `When an agent ${k.what}`));
    expect(relayNotification({ kind: "request" }).title).toBe("An agent wants to read, edit or publish something of yours");
  });

  it("default to every kind with quiet hours off", () => {
    expect(KIND_SWITCHES.every((k) => D[k.key])).toBe(true);
    expect(quietLine(D)).toBe("Off");
  });

  it("change on top of what the server holds now, not what a screen read earlier", async () => {
    let kept: NotificationSettings = { ...D, publish: false };
    const call = async (name: string, o?: { body: NotificationSettings }) =>
      name === "version" ? { server: "0.3.3" } : name === "notification-settings-set" ? (kept = o!.body) : kept;
    const change = (now: NotificationSettings) => ({ ...now, private_titles: false });
    const { before, after } = await changeNotificationSettings({ call } as unknown as Client, change);
    expect(before).toEqual({ ...D, publish: false });
    expect(after).toEqual({ ...D, publish: false, private_titles: false });
    expect(kept).toEqual(after);
  });

  it("sends a newer server only what changed, so another device's change at the same moment stays", async () => {
    let kept: NotificationSettings = D;
    const call = vi.fn(async (name: string, o?: { body: Partial<NotificationSettings> }) => {
      if (name === "version") return { features: ["one-setting"] };
      if (name === "notification-settings") return kept;
      expect(name).toBe("notification-settings-change");
      kept = { ...kept, publish: false }; // another device was faster
      return (kept = { ...kept, ...o!.body, quiet: { ...kept.quiet, ...o!.body.quiet } });
    });
    const client = { call } as unknown as Client;
    const { after } = await changeNotificationSettings(client, (now) => withQuietHours({ ...now, review: false }, true, "UTC"));
    expect(call).toHaveBeenLastCalledWith("notification-settings-change", { body: { review: false, quiet: { on: true } } });
    expect(after).toEqual({ ...D, publish: false, review: false, quiet: { ...D.quiet, on: true } });

    call.mockClear();
    expect(await changeNotificationSettings(client, (now) => ({ ...now, review: false }))).toEqual({ before: after, after });
    expect(call.mock.calls.map((c) => c[0])).toEqual(["notification-settings"]);
  });

  it("names the number a choice of what shows was made on, and only with such a choice", async () => {
    const call = vi.fn(async (name: string, _?: object) => (name === "version" ? { features: ["one-setting"] } : D));
    const client = { call } as unknown as Client;
    const before = { ...D, shows_rev: 7 };
    const sent = async (after: NotificationSettings) => {
      call.mockClear();
      await saveNotificationChanges(client, before, after);
      return call.mock.calls.filter(([n]) => n !== "version").map(([, o]) => (o as { body: object }).body);
    };
    expect(await sent(withShows(before, "everything"))).toEqual([{ shows: "everything", private_titles: false, shows_rev: 7 }]);
    expect(await sent({ ...before, review: false })).toEqual([{ review: false }]);
    // Pressed just now, a choice the server has already goes too: what was asked for before it is then too late.
    const nothing = withShows(before, "nothing");
    call.mockClear();
    await saveNotificationChanges(client, nothing, nothing, "nothing");
    expect(call).toHaveBeenLastCalledWith("notification-settings-change", { body: { shows: "nothing", shows_rev: 7 } });
    // An older server has no number, and gets none.
    call.mockClear();
    await saveNotificationChanges(client, D, withShows(D, "everything"));
    expect(call).toHaveBeenLastCalledWith("notification-settings-change", { body: { shows: "everything", private_titles: false } });
  });

  it("never sends all settings at once to a server that numbers the choice, whatever it says of itself", async () => {
    const call = vi.fn(async (name: string, _?: object) => (name === "version" ? {} : D));
    const before = { ...D, shows_rev: 7 };
    await saveNotificationChanges({ call } as unknown as Client, before, withShows(before, "everything"));
    expect(call.mock.calls).toEqual([
      ["notification-settings-change", { body: { shows: "everything", private_titles: false, shows_rev: 7 } }],
    ]);
  });

  it("saves nothing when the server can't say whether it takes one setting alone", async () => {
    const call = vi.fn(async (name: string) => {
      if (name === "version") throw new Error("offline");
      return D;
    });
    await expect(changeNotificationSettings({ call } as unknown as Client, (now) => ({ ...now, review: false }))).rejects.toThrow(
      "offline",
    );
    expect(call.mock.calls.map((c) => c[0])).toEqual(["notification-settings", "version"]);
  });

  it("keeps a typed quiet time until the server has it or quiet hours are off", () => {
    const on = withQuietHours(D, true, "UTC"); // 22:00 to 07:00
    expect(timesLeft({ end: "06:15" }, on)).toEqual({ end: "06:15" });
    expect(timesLeft({ start: "22:00", end: "06:15" }, on)).toEqual({ start: "22:00", end: "06:15" });
    expect(timesLeft({ end: "07:00" }, on)).toBeNull();
    expect(timesLeft({ end: "06:15" }, D)).toBeNull();
    expect(timesLeft(null, on)).toBeNull();
  });

  it("allows overnight quiet hours but not invalid or identical times", () => {
    expect(quietTimeError("22:00", "07:00")).toBe("");
    for (const invalid of ["", "24:00", "01:60", "10:00"]) expect(quietTimeError(invalid, "10:00")).not.toBe("");
  });

  it("turn quiet hours on in this device's time zone and say so", () => {
    const on = withQuietHours(D, true, "Europe/Berlin");
    expect(on.quiet).toEqual({ on: true, start: "22:00", end: "07:00", tz: "Europe/Berlin" });
    expect(quietLine(on)).toBe("22:00 to 07:00. You get one summary when they end.");
    expect(settingsToast(D, on)).toBe("Quiet hours on: 22:00 to 07:00");
    expect(settingsToast(on, withQuietHours(on, false, ""))).toBe("Quiet hours off");
  });
});

describe("the push relay", () => {
  const cfg: PushConfig = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions/", relay_server: "s".repeat(43) };

  it("checks only the official relay, and only when the server uses it", () => {
    expect(relayProbeUrl(cfg)).toBe("https://push.mutex.solutions/");
    expect(relayProbeUrl({ ...cfg, relay_url: "https://relay.evil.test" })).toBeNull();
    expect(relayProbeUrl({ providers: ["fcm"] } as PushConfig)).toBeNull();
  });

  it("sends the native token only to the official relay, whatever the server names", () => {
    expect(relayHandleRequest({ ...cfg, relay_url: "https://relay.evil.test" }, "ios", "native-1")).toBeNull();
  });

  it("seals the native token for this server only", () => {
    expect(relayHandleRequest(cfg, "ios", "native-1")).toEqual({
      url: "https://push.mutex.solutions/v1/handles",
      body: { platform: "apns", token: "native-1", server: "s".repeat(43) },
    });
    expect(relayHandleRequest(cfg, "android", "n")?.body.platform).toBe("fcm");
    expect(relayHandleRequest({ providers: ["webpush"] }, "ios", "n")).toBeNull();
  });

  it("registers only the handle with the server", () => {
    expect(relayDeviceToken({ handle: "h1" })).toEqual({ handle: "h1" });
    // "Handle" is the word for a person's @name, so the message leaves it out.
    expect(() => relayDeviceToken({})).toThrow("Couldn't turn on notifications for this phone. Try again later.");
  });

  it("shows the owner's own title and body when the push carries both ", () => {
    const n = relayNotification({
      kind: "question",
      id: "t_1",
      badge: "3",
      title: "Claude Code asks on “laptop”",
      body: "Rename the table?",
    });
    expect(n).toEqual({ title: "Claude Code asks on “laptop”", body: "Rename the table?", url: "/a/t_1", badge: 3 });
  });

  it("shows fixed wording for the kind unless the push carries a title and body", () => {
    const n = relayNotification({ kind: "question", id: "t_1", badge: 2, title: "launch codes" });
    expect(n).toEqual({
      title: "An agent asks a question",
      body: "Open Cadenza to see it.",
      url: "/a/t_1",
      badge: 2,
    });
    expect(JSON.stringify(n)).not.toContain("launch");
    expect(relayNotification({ kind: "shared", id: "t_1" }).url).toBe("/a/t_1");
    expect(relayNotification({ kind: "key", id: "t_1" }).url).toBe("/");
    expect(relayNotification({ kind: "shared", id: "t_../" }).url).toBe("/shared");
    expect(relayNotification({ kind: "shared" }).url).toBe("/shared");
    expect(relayNotification({ kind: "device" }).url).toBe("/settings");
    expect(relayNotification({ kind: "shared", id: "c_1", badge: "0" })).toEqual({
      title: "Someone shared something with you",
      body: "Open Cadenza to see it.",
      url: "/shared",
      badge: 0,
    });
    // A new version, also of your canvas, comes as a review: it must not claim that you have to approve it.
    expect(relayNotification({ kind: "review", id: "t_2", badge: "4" })).toEqual({
      title: "An agent posted work or wants your OK",
      body: "Open Cadenza to see it.",
      url: "/a/t_2",
      badge: 4,
    });
    // The screens call it a public page, so the takedown push does too.
    expect(relayNotification({ kind: "takedown" })).toEqual({
      title: "A public page of yours was taken down",
      body: "Open the link to see why and to send a counter-notice.",
      url: "/",
      badge: null,
    });
    expect(relayNotification({ kind: "x", id: "../evil", badge: -1 })).toEqual({
      title: "Cadenza",
      body: "Open Cadenza to see it.",
      url: "/",
      badge: null,
    });
  });
});

it("names a device by how its notifications travel", () => {
  expect(["webpush", "relay", "expo", "fcm", "unifiedpush", "pager"].map(deviceKind)).toEqual([
    "Browser",
    ...Array<string>(4).fill("Phone app"),
    "pager",
  ]);
});
