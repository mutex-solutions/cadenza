import { describe, expect, it } from "vitest";
import { RELAY_HANDLE_TTL_MS } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import { ensurePushRegistration, type DeviceRegistration } from "./pushRegistration";
import { T0, SERVER, tokenHash, setup, paramsOf, activeDevice, registrationAnswers } from "../test/pushServer";

describe("a phone that is missing from the server's list", () => {
  const good: DeviceRegistration = {
    deviceId: "d-old",
    route: "relay",
    relayServer: SERVER,
    registeredAt: T0,
    expiresAt: T0 + RELAY_HANDLE_TTL_MS,
    tokenHash,
  };
  const ended = { ...good, expiresAt: T0 - 1 };
  const otherToken = { ...good, tokenHash: "00000000" };
  const line = { id: "n", device: "d-other", provider: "relay", title: "", body: "", status: "sent", created_at: T0 };
  const full = Array.from({ length: 100 }, () => line);
  const gone = { ...line, device: "d-old", status: "failed", error: "device no longer registered; disabled" };
  const unknownToServer = new ApiError("not_found", "no device d-old", 404);

  it.each([
    ["the push address ended, as the log says", good, [gone], {}, "again"],
    ["the server doesn't know it, as after an older backup", good, [], unknownToServer, "again"],
    ["removed on another device", good, [], {}, "off"],
    ["removed on another device, then its address ended", ended, [], {}, "off"],
    ["removed on another device, and the log went on", good, full, {}, "off"],
    ["its address ended and the log no longer says so", ended, full, {}, "never"],
    ["its token changed and the log no longer says so", otherToken, full, {}, "never"],
    ["the server can't answer now", good, [], new ApiError("internal", "busy", 503), "kept"],
  ] as const)("%s", async (_why, saved, items, remove, then) => {
    const s = setup({
      saved,
      answers: { ...registrationAnswers(), devices: { devices: [] }, notifications: { items }, "device-remove": remove },
    });
    await ensurePushRegistration(s.d).catch(() => undefined);
    const did = s.mem.clear.mock.calls.length
      ? "off"
      : s.mem.forget.mock.calls.length
        ? "never"
        : s.mem.current() === saved
          ? "kept"
          : "again";
    expect(did).toBe(then);
    expect(s.d.askPermission).not.toHaveBeenCalled();
  });

  it("is made anew when it came from an earlier sign-in of the same person", async () => {
    const s = setup({ saved: { ...good, earlier: true }, answers: { ...registrationAnswers(), devices: activeDevice("d-old") } });
    expect((await ensurePushRegistration(s.d))?.deviceId).toBe("d-new");
    expect(s.mem.current()).not.toHaveProperty("earlier");
    expect(paramsOf(s.calls, "device-remove")).toEqual({ id: "d-old" });
  });
});
