import { describe, expect, it } from "vitest";
import { deviceName, pushSupport, urlBase64ToUint8Array } from "./push.ts";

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
  it("tells iPhone users to install first", () => {
    const nav = { userAgent: "iPhone", platform: "iPhone", maxTouchPoints: 5 } as unknown as Navigator;
    const win = { matchMedia: () => ({ matches: false }) } as unknown as Window;
    expect(pushSupport(nav, win)).toBe("ios-needs-install");
    const plain = { userAgent: "Firefox", platform: "Linux", maxTouchPoints: 0 } as unknown as Navigator;
    expect(pushSupport(plain, {} as Window)).toBe("unsupported");
  });
});
