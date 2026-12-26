import { describe, expect, it, vi } from "vitest";
import { ApiError, type Client } from "@cadenza/app-transport";
import {
  byClientKind,
  clientKind,
  DeviceRefusedError,
  approveFacts,
  cancelApproval,
  newInstallId,
  pendingDetail,
  pendingLine,
  requestApproval,
  trustedLine,
  waitForApproval,
} from "./approval.ts";

const REQ = { request_id: "r1", code: "KQ7-4XM", secret: "s3cret", expires: 10_000 };

function fakeClient(answers: object[]): { client: Client; call: ReturnType<typeof vi.fn> } {
  const call = vi.fn(async () => answers.shift());
  return { client: { call } as unknown as Client, call };
}

describe("requestApproval", () => {
  it("sends the device name, or a default when blank, and its kind", async () => {
    const { client, call } = fakeClient([REQ, REQ]);
    expect(await requestApproval(client, { name: " Pixel 9 ", kind: "phone" })).toBe(REQ);
    await requestApproval(client, { name: " ", kind: "browser" });
    expect(call.mock.calls).toEqual([
      ["trusted-device-request", { body: { name: "Pixel 9", kind: "phone" } }],
      ["trusted-device-request", { body: { name: "New device", kind: "browser" } }],
    ]);
  });
  it("says which install asks and what kind of device it is", async () => {
    const { client, call } = fakeClient([REQ]);
    await requestApproval(client, { name: "Pixel 9", installId: "0123456789abcdef0123456789abcdef", kind: "phone" });
    expect(call).toHaveBeenCalledWith("trusted-device-request", {
      body: { name: "Pixel 9", install_id: "0123456789abcdef0123456789abcdef", kind: "phone" },
    });
  });
  it("makes an install id the server accepts from random bytes", () => {
    const id = newInstallId((n) => new Uint8Array(n).map((_, i) => i * 17));
    expect(id).toBe("00112233445566778899aabbccddeeff");
  });
});

describe("cancelApproval", () => {
  it("tells the server with the device's secret, and never throws", async () => {
    const { client, call } = fakeClient([{}]);
    await cancelApproval(client, REQ);
    expect(call).toHaveBeenCalledWith("trusted-device-cancel", { params: { id: "r1" }, body: { secret: "s3cret" } });
    const offline = { call: vi.fn(async () => Promise.reject(new Error("offline"))) } as unknown as Client;
    await expect(cancelApproval(offline, REQ)).resolves.toBeUndefined();
  });
});

describe("clientKind", () => {
  it.each([
    [{ kind: "phone", name: "x" }, "phone"],
    [{ kind: "app", name: "x" }, "phone"],
    [{ kind: "browser", name: "Pixel 9 (Cadenza app)" }, "phone"],
    [{ kind: "browser", name: "Chrome on Android" }, "browser"],
    [{ kind: "", name: "SM-F971B (Cadenza app)" }, "phone"],
    [{ kind: "", name: "Chrome on Linux" }, "browser"],
    [{ name: "Firefox" }, "browser"],
  ])("puts %j under %s", (d, want) => {
    expect(clientKind(d)).toBe(want);
  });
  it("splits a list in order", () => {
    const list = [
      { kind: "browser", name: "a" },
      { kind: "phone", name: "b" },
      { kind: "browser", name: "c" },
    ];
    expect(byClientKind(list)).toEqual({ phone: [list[1]], browser: [list[0], list[2]] });
  });
});

describe("waitForApproval", () => {
  const sleep = vi.fn(async () => undefined);
  it("polls with the secret until approved and returns the sign-in", async () => {
    const { client, call } = fakeClient([
      { status: "pending" },
      { status: "pending" },
      { status: "approved", token: "tok", device_id: "d1" },
    ]);
    expect(await waitForApproval(client, REQ, { sleep, now: () => 0 })).toEqual({ token: "tok", deviceId: "d1" });
    expect(call).toHaveBeenCalledTimes(3);
    expect(call.mock.calls[0]).toEqual(["trusted-device-poll", { params: { id: "r1" }, body: { secret: "s3cret" } }]);
  });
  it("returns a phone's refresh token and when its access token runs out (Public mode)", async () => {
    const { client } = fakeClient([
      { status: "approved", token: "cz_at_1", refresh_token: "cz_rt_1", device_id: "d1", expires: 900, account: "ana@example.com" },
    ]);
    expect(await waitForApproval(client, REQ, { sleep, now: () => 0 })).toEqual({
      token: "cz_at_1",
      deviceId: "d1",
      account: "ana@example.com",
      refreshToken: "cz_rt_1",
      expiresAt: 900,
    });
  });
  it.each(["denied", "expired"] as const)("stops when the server says %s", async (status) => {
    const { client } = fakeClient([{ status }]);
    await expect(waitForApproval(client, REQ, { sleep, now: () => 0 })).rejects.toMatchObject({ reason: status });
  });
  it("stops when the code's time is up or the person cancels, without asking the server", async () => {
    const { client, call } = fakeClient([]);
    await expect(waitForApproval(client, REQ, { sleep, now: () => 10_000 })).rejects.toBeInstanceOf(DeviceRefusedError);
    await expect(waitForApproval(client, REQ, { sleep, now: () => 0, cancelled: () => true })).rejects.toMatchObject({
      reason: "cancelled",
    });
    expect(call).not.toHaveBeenCalled();
  });
  it("drops an approval that arrives after the person cancelled", async () => {
    let cancelled = false;
    const call = vi.fn(async () => {
      cancelled = true; // Cancel pressed while this poll was in flight.
      return { status: "approved", token: "tok", device_id: "d1" };
    });
    const client = { call } as unknown as Client;
    await expect(waitForApproval(client, REQ, { sleep, now: () => 0, cancelled: () => cancelled })).rejects.toMatchObject({
      reason: "cancelled",
    });
    expect(call).toHaveBeenCalledTimes(1);
  });
  it("asks again when an answer is lost, then gives up once the server stays out of reach", async () => {
    const lost = () => new ApiError("offline", "Can't reach the Cadenza server.", 0);
    let n = 0;
    const call = vi.fn(async () => {
      if (++n === 2) throw lost();
      return n < 4 ? { status: "pending" } : { status: "approved", token: "tok", device_id: "d1" };
    });
    expect(await waitForApproval({ call } as unknown as Client, REQ, { sleep, now: () => 0 })).toEqual({ token: "tok", deviceId: "d1" });
    const always = vi.fn(async () => {
      throw lost();
    });
    await expect(waitForApproval({ call: always } as unknown as Client, REQ, { sleep, now: () => 0 })).rejects.toMatchObject({
      offline: true,
    });
    expect(always).toHaveBeenCalledTimes(6);
  });
  it("waits out a rate limit as long as the server asks, then gives up after a run of them", async () => {
    const limit = () => new ApiError("rate_limited", "too many attempts", 429, "try again in 30 s", undefined, { retryAfter: 30 });
    const waits: number[] = [];
    const slept = async (ms: number) => {
      waits.push(ms);
    };
    let n = 0;
    const call = vi.fn(async () => {
      if (++n === 1) throw limit();
      return { status: "approved", token: "tok", device_id: "d1" };
    });
    expect(await waitForApproval({ call } as unknown as Client, REQ, { sleep: slept, now: () => 0 })).toEqual({
      token: "tok",
      deviceId: "d1",
    });
    expect(waits).toEqual([30_000]);
    const always = vi.fn(async () => {
      throw limit();
    });
    await expect(waitForApproval({ call: always } as unknown as Client, REQ, { sleep: slept, now: () => 0 })).rejects.toMatchObject({
      rateLimited: true,
    });
    expect(always).toHaveBeenCalledTimes(6);
  });
  it("says why it stopped", () => {
    expect(new DeviceRefusedError("denied").message).toMatch(/denied/);
    expect(new DeviceRefusedError("expired").message).toMatch(/expired/);
  });
});

describe("wording", () => {
  it("names the waiting device and its code", () => {
    expect(pendingLine({ name: "Pixel 9 (Chrome)", code: "482 193" })).toBe("Pixel 9 (Chrome) wants to connect and shows code 482 193.");
  });
  it("says what kind of device asked, when and from where", () => {
    const now = 3_600_000;
    expect(pendingDetail({ kind: "phone", where: "203.0.113.7", created_at: now - 120_000 }, now)).toBe(
      "Phone · asked 2 min ago · from 203.0.113.7",
    );
    expect(pendingDetail({ kind: "browser", created_at: now }, now)).toBe("Browser · asked just now");
  });
  it("tells the approver what the server saw, not what the device says", () => {
    const now = 3_600_000;
    expect(approveFacts({ kind: "browser", where: "203.0.113.7", created_at: now - 120_000 }, now)).toBe(
      "This server saw a browser ask 2 min ago, from 203.0.113.7.",
    );
    expect(approveFacts({ kind: "phone", created_at: now }, now)).toBe("This server saw a phone ask just now.");
  });
  it("says when a device was approved and last seen", () => {
    const now = 10 * 86_400_000;
    expect(trustedLine({ created_at: now - 2 * 86_400_000, last_seen_at: now - 300_000 }, now)).toBe(
      "approved 2 d ago · last seen 5 min ago",
    );
    expect(trustedLine({ created_at: now, last_seen_at: 0 }, now)).toBe("approved just now");
    expect(trustedLine({ created_at: 0, last_seen_at: 0 }, now)).toBe("approved on 1970-01-01");
  });
});
