import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import {
  changeNotificationSettings,
  DEFAULT_NOTIFICATION_SETTINGS as D,
  KIND_SWITCHES,
  privateTitlesLine,
  privateTitlesWait,
  quietLine,
  quietTimeError,
  settingsToast,
  timesLeft,
  withQuietHours,
} from "./preferences.ts";
import { relayDeviceToken, relayHandleRequest, relayNotification, relayProbeUrl } from "./relay.ts";

describe("notification settings", () => {
  it("says that the OK switch also covers work an agent posts", () => {
    const review = KIND_SWITCHES.find((k) => k.key === "review");
    expect(review && "note" in review && review.note).toBe("Also when an agent posts work for you to look at, or changes your note.");
  });

  it("says that the request switch also covers an agent that wants to edit", () => {
    const words = "wants to read, edit or publish something of yours";
    expect(KIND_SWITCHES.find((k) => k.key === "request")?.label).toBe(`When an agent ${words}`);
    expect(relayNotification({ kind: "request" }).title).toBe(`An agent ${words}`);
  });

  it("default to every kind with private titles on and quiet hours off", () => {
    expect(KIND_SWITCHES.every((k) => D[k.key])).toBe(true);
    expect(D.private_titles).toBe(true);
    expect(quietLine(D)).toBe("Off");
  });

  it("say what shows with private titles, and who carries the titles without them", () => {
    const off = { ...D, private_titles: false };
    const shows = "Titles show on the lock screen: the agent's short title, never its work.";
    const hides = "Lock screens show “An agent asks a question”, never what it wrote.";
    const official: PushConfig = { providers: ["relay", "webpush"], relay_url: "https://push.mutex.solutions/" };
    for (const push of [null, official]) {
      expect(privateTitlesLine(D, push)).toBe(`${hides} If you turn this off, titles pass through our relay and Apple or Google.`);
      expect(privateTitlesLine(off, push)).toBe(`${shows} They pass through our relay and Apple or Google.`);
    }
    // Before the server has answered, no carrier is named, as it could be the wrong one.
    expect(privateTitlesLine(D, undefined)).toBe(hides);
    expect(privateTitlesLine(off, undefined)).toBe(shows);
    const own = { ...official, relay_url: "https://push.example.com" };
    expect(privateTitlesLine(off, own)).toBe(`${shows} They pass through this server's relay and Apple or Google.`);
    expect(privateTitlesLine(off, { providers: ["expo", "fcm"] })).toBe(`${shows} They pass through Expo and Apple or Google.`);
    expect(privateTitlesLine(off, { providers: ["fcm", "webpush"] })).toBe(`${shows} They pass through Google.`);
    expect(privateTitlesLine(off, { providers: ["webpush"] })).toBe(shows);
    expect(privateTitlesLine(D, { providers: ["webpush"] })).toBe(hides);
  });

  it("can't show titles before the app knows who carries them, but can always hide them", () => {
    const off = { ...D, private_titles: false };
    expect(privateTitlesWait(D, undefined)).toBe(true);
    for (const push of [null, { providers: ["webpush"] }]) expect(privateTitlesWait(D, push)).toBe(false);
    for (const push of [undefined, null]) expect(privateTitlesWait(off, push)).toBe(false);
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

  it("say what private titles do", () => {
    expect(settingsToast(D, { ...D, private_titles: false })).toBe("Titles show on the lock screen");
    expect(settingsToast({ ...D, private_titles: false }, D)).toBe("Private titles on");
    expect(settingsToast(D, { ...D, question: false })).toBe("Saved");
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

  it("shows the owner's own title and body when the push carries both (private titles off)", () => {
    const n = relayNotification({
      kind: "question",
      id: "t_1",
      badge: "3",
      title: "Claude Code · vm2 — Rename the table?",
      body: "Has a question for you.",
    });
    expect(n).toEqual({ title: "Claude Code · vm2 — Rename the table?", body: "Has a question for you.", url: "/a/t_1", badge: 3 });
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
