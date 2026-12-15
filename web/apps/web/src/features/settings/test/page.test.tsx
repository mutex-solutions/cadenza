import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../test/helpers.tsx";
import { SessionProvider } from "../../../app/session.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

afterEach(() => vi.unstubAllGlobals());

function stubPush() {
  const subscription = {
    toJSON: () => ({ endpoint: "https://push.example/abc", keys: { p256dh: "k", auth: "a" } }),
    options: { applicationServerKey: null },
    unsubscribe: vi.fn(async () => true),
  };
  const reg = { pushManager: { getSubscription: vi.fn(async () => null), subscribe: vi.fn(async () => subscription) } };
  vi.stubGlobal("navigator", {
    userAgent: "Mozilla/5.0 (Linux; Android 14) Chrome/130.0",
    platform: "Linux",
    maxTouchPoints: 5,
    serviceWorker: {
      register: vi.fn(async () => reg),
      ready: Promise.resolve(reg),
      getRegistration: vi.fn(async () => ({ pushManager: { getSubscription: async () => subscription } })),
    },
  });
  vi.stubGlobal("PushManager", function PushManager() {});
  vi.stubGlobal("Notification", { requestPermission: vi.fn(async () => "granted") });
}

describe("Settings page", () => {
  it("shows the server, about, and logs out", async () => {
    const onLogout = vi.fn();
    const { services } = makeServices(settingsRoutes());
    renderWith(
      <SessionProvider value={{ logout: onLogout }}>
        <SettingsPage params={{}} />
      </SessionProvider>,
      services,
    );
    expect(await screen.findByText("1.2.3 · API 1")).toBeTruthy();
    expect(screen.getByText("Open source, Apache 2.0")).toBeTruthy();
    expect(screen.getByText("Mutex Solutions")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(onLogout).toHaveBeenCalled();
  });

  it("shows Local-mode device approval as coming", async () => {
    const { services } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{}} />, services);
    const devices = await screen.findByRole("region", { name: "Your devices" });
    expect(within(devices).getByText("This browser")).toBeTruthy();
    expect(within(devices).getByText(/Coming with the next server update/)).toBeTruthy();
  });

  it("shows a load error from the server", async () => {
    const { services } = makeServices(
      settingsRoutes({ "GET /v1/grants": () => ({ status: 500, body: { error: { kind: "internal", message: "boom" } } }) }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByText("boom")).toBeTruthy();
  });

  it("turns browser notifications on and off, lists devices and sends a test", async () => {
    stubPush();
    let devices = [{ id: "d_0", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /v1/devices": () => ({ body: { devices } }),
        "GET /v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }),
        "POST /v1/devices": () => {
          devices = [...devices, { id: "d_1", provider: "webpush", name: "Chrome on Android", created_at: 1, last_ok_at: 0 }];
          return { body: { device_id: "d_1" } };
        },
        "DELETE /v1/devices/d_1": () => {
          devices = devices.filter((d) => d.id !== "d_1");
          return {};
        },
        "POST /v1/notifications/test": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByText("Android app · nothing delivered yet")).toBeTruthy();
    const sw = screen.getByRole("switch", { name: "Browser notifications" });
    fireEvent.click(sw);
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("true"));
    expect(await screen.findByText("Chrome on Android (this browser)")).toBeTruthy();
    expect(localStorage.getItem("cadenza.device")).toBe("d_1");

    fireEvent.click(screen.getByRole("button", { name: "Send a test notification" }));
    expect(await screen.findByText(/Sent. It should arrive/)).toBeTruthy();
    expect(f.of("POST", "/v1/notifications/test")).toHaveLength(1);

    fireEvent.click(sw);
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
    expect(f.of("DELETE", "/v1/devices/d_1")).toHaveLength(1);
  });

  it("removes another device", async () => {
    stubPush();
    let devices = [{ id: "d_9", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /v1/devices": () => ({ body: { devices } }),
        "DELETE /v1/devices/d_9": () => {
          devices = [];
          return {};
        },
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Remove Pixel 6a" }));
    await waitFor(() => expect(f.of("DELETE", "/v1/devices/d_9")).toHaveLength(1));
    expect(await screen.findByText("Pixel 6a no longer gets notifications")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Remove Pixel 6a" })).toBeNull());
  });
});
