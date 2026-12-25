import { ApiError, type Client } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { deviceName, disablePush, pushSupport, savedDeviceId, urlBase64ToUint8Array } from "./push.ts";

describe("push helpers", () => {
  it("decodes base64url keys", () => {
    expect(Array.from(urlBase64ToUint8Array("BAEC"))).toEqual([4, 1, 2]);
    expect(Array.from(urlBase64ToUint8Array("-_8"))).toEqual([251, 255]);
  });
  it("names devices plainly", () => {
    expect(deviceName("Mozilla/5.0 (iPhone; CPU iPhone OS 17_0 like Mac OS X) Version/17.0 Mobile/15E148 Safari/604.1")).toBe(
      "Safari on iPhone",
    );
    expect(deviceName("Mozilla/5.0 (Windows NT 10.0) Chrome/130 Safari/537 Edg/130")).toBe("Edge on Windows");
    expect(deviceName("Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Chrome/130 Safari/537")).toBe("Chrome on macOS");
    expect(deviceName("curl")).toBe("Browser");
  });
  it("turns notifications off when another browser removed this one already", async () => {
    localStorage.setItem("cadenza.device", "d_9");
    const unsubscribe = vi.fn(async () => true);
    const registration = { pushManager: { getSubscription: async () => ({ unsubscribe }) } };
    const nav = { serviceWorker: { getRegistration: async () => registration } } as unknown as Navigator;
    const client = { call: () => Promise.reject(new ApiError("not_found", "no device d_9", 404)) } as unknown as Client;
    await disablePush(client, nav);
    expect(savedDeviceId()).toBeNull();
    expect(unsubscribe).toHaveBeenCalledOnce();
  });
  it("tells iPhone users to install first", () => {
    const nav = { userAgent: "iPhone", platform: "iPhone", maxTouchPoints: 5 } as unknown as Navigator;
    const win = { matchMedia: () => ({ matches: false }) } as unknown as Window;
    expect(pushSupport(nav, win)).toBe("ios-needs-install");
    const plain = { userAgent: "Firefox", platform: "Linux", maxTouchPoints: 0 } as unknown as Navigator;
    expect(pushSupport(plain, {} as Window)).toBe("unsupported");
  });
});
