import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import { DeviceRefusedError, pendingLine, requestApproval, trustedLine, waitForApproval } from "./approval.ts";

const REQ = { request_id: "r1", code: "KQ7-4XM", secret: "s3cret", expires: 10_000 };

function fakeClient(answers: object[]): { client: Client; call: ReturnType<typeof vi.fn> } {
  const call = vi.fn(async () => answers.shift());
  return { client: { call } as unknown as Client, call };
}

describe("requestApproval", () => {
  it("sends the device name, or a default when blank", async () => {
    const { client, call } = fakeClient([REQ, REQ]);
    expect(await requestApproval(client, " Pixel 9 ")).toBe(REQ);
    await requestApproval(client, " ");
    expect(call.mock.calls).toEqual([
      ["trusted-device-request", { body: { name: "Pixel 9" } }],
      ["trusted-device-request", { body: { name: "New device" } }],
    ]);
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
  it("says why it stopped", () => {
    expect(new DeviceRefusedError("denied").message).toMatch(/denied/);
    expect(new DeviceRefusedError("expired").message).toMatch(/expired/);
  });
});

describe("wording", () => {
  it("names the waiting device and its code", () => {
    expect(pendingLine({ name: "Pixel 9 (Chrome)", code: "482 193" })).toBe("Pixel 9 (Chrome) wants to connect and shows code 482 193.");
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
