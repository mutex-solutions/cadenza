import { describe, expect, it } from "vitest";
import type { PushConfig } from "@cadenza/app-transport/api";
import {
  DEFAULT_NOTIFICATION_SETTINGS as D,
  KIND_SWITCHES,
  privateTitlesLine,
  quietLine,
  quietTimeError,
  settingsToast,
  withQuietHours,
} from "./preferences.ts";
import { relayDeviceToken, relayHandleRequest, relayNotification, relayProbeUrl } from "./relay.ts";

describe("notification settings", () => {
  it("says that the OK switch also covers work an agent posts", () => {
    const review = KIND_SWITCHES.find((k) => k.key === "review");
    expect(review && "note" in review && review.note).toBe("Also when an agent posts work for you to look at.");
  });

  it("default to every kind with private titles on and quiet hours off", () => {
    expect(KIND_SWITCHES.every((k) => D[k.key])).toBe(true);
    expect(D.private_titles).toBe(true);
    expect(quietLine(D)).toBe("Off");
    expect(privateTitlesLine(D)).toBe("Lock screens show “An agent asks a question”, never what it wrote.");
    expect(privateTitlesLine({ ...D, private_titles: false })).toBe(
      "Titles show on the lock screen: the agent's short title, never its work.",
    );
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
    expect(() => relayDeviceToken({})).toThrow(/handle/);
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
    expect(relayNotification({ kind: "device" }).url).toBe("/settings");
    expect(relayNotification({ kind: "shared", id: "c_1", badge: "0" })).toEqual({
      title: "Someone shared something with you",
      body: "Open Cadenza to see it.",
      url: "/shared",
      badge: 0,
    });
    expect(relayNotification({ kind: "review", id: "t_2", badge: "4" }).badge).toBe(4);
    expect(relayNotification({ kind: "x", id: "../evil", badge: -1 })).toEqual({
      title: "Cadenza",
      body: "Open Cadenza to see it.",
      url: "/",
      badge: null,
    });
  });
});
