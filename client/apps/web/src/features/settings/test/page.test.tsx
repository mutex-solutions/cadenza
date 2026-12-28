import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { SessionProvider } from "../../../app/session.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

afterEach(() => vi.unstubAllGlobals());

function stubPush(subscribe?: () => Promise<never>) {
  const subscription = {
    toJSON: () => ({ endpoint: "https://push.example/abc", keys: { p256dh: "k", auth: "a" } }),
    options: { applicationServerKey: null },
    unsubscribe: vi.fn(async () => true),
  };
  const reg = { pushManager: { getSubscription: vi.fn(async () => null), subscribe: vi.fn(subscribe ?? (async () => subscription)) } };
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
      <SessionProvider value={{ logout: onLogout, accountDeleted: onLogout }}>
        <SettingsPage params={{ "*": "server" }} />
      </SessionProvider>,
      services,
    );
    expect(await screen.findByText("1.2.3 · API 1")).toBeTruthy();
    expect(screen.getByText("Open source, Apache 2.0")).toBeTruthy();
    expect(screen.getByText("Mutex Solutions")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Sign out" }));
    expect(onLogout).toHaveBeenCalled();
  });

  it.each([
    ["server", "local"],
    ["account", "public"],
  ])("draws nothing anew in %s when the server's answers come late, so the keyboard keeps its place", async (section, mode) => {
    let answer: () => void = () => undefined;
    const late = new Promise<void>((r) => (answer = r));
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/version": async () => {
          await late;
          return { body: { server: "1.2.3", api: 1, mode, min_cli_version: "1", min_app_version: "1", setup_needed: false } };
        },
        "GET /api/v1/me": () => ({ body: { owner_id: "o_1", role: "owner", email: "", name: "" } }),
        "GET /api/v1/auth/settings": () => ({ body: { home_password: false } }),
      }),
    );
    const drawn = new Map<string, Set<Element>>();
    const look = () => {
      for (const [what, found] of [
        ["licences", document.querySelector("a[href='/settings/licences']")],
        ["data", document.getElementById("set-data")],
      ] as const)
        if (found) drawn.set(what, (drawn.get(what) ?? new Set()).add(found));
    };
    const watch = new MutationObserver(look);
    watch.observe(document.body, { childList: true, subtree: true });
    try {
      renderWith(<SettingsPage params={{ "*": section }} />, services);
      await screen.findByRole("heading", { name: "Data" });
      look();
      answer();
      await screen.findByText("1.2.3 · API 1");
      await screen.findByRole("link", { name: /^Open-source licences/ });
      look();
      expect(Object.fromEntries([...drawn].map(([what, els]) => [what, els.size]))).toEqual({ licences: 1, data: 1 });
    } finally {
      watch.disconnect();
    }
  });

  it("shows a load error from the server", async () => {
    const { services } = makeServices(
      settingsRoutes({ "GET /api/v1/grants": () => ({ status: 500, body: { error: { kind: "internal", message: "boom" } } }) }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByText("Boom.")).toBeTruthy();
  });

  it("turns browser notifications on and off, lists devices and sends a test", async () => {
    stubPush();
    let devices = [{ id: "d_0", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/devices": () => ({ body: { devices } }),
        "GET /api/v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }),
        "POST /api/v1/devices": () => {
          devices = [...devices, { id: "d_1", provider: "webpush", name: "Chrome on Android", created_at: 1, last_ok_at: 0 }];
          return { body: { device_id: "d_1" } };
        },
        "DELETE /api/v1/devices/d_1": () => {
          devices = devices.filter((d) => d.id !== "d_1");
          return {};
        },
        "POST /api/v1/notifications/test": () => ({}),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    expect(await screen.findByText("Phone app · nothing delivered yet")).toBeTruthy();
    const sw = screen.getByRole("switch", { name: "Browser notifications" });
    fireEvent.click(sw);
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("true"));
    expect(await screen.findByText("Chrome on Android (this browser)")).toBeTruthy();
    expect(localStorage.getItem("cadenza.device")).toBe("d_1");

    fireEvent.click(screen.getByRole("button", { name: "Test all devices" }));
    expect(await screen.findByText("Sent to at least one device. Check this browser for the alert.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/notifications/test")).toHaveLength(1);

    fireEvent.click(sw);
    await waitFor(() => expect(sw.getAttribute("aria-checked")).toBe("false"));
    expect(f.of("DELETE", "/api/v1/devices/d_1")).toHaveLength(1);
  });

  it("names a phone in plain words and says beside a device why its test failed", async () => {
    stubPush();
    const items: unknown[] = [];
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/devices": () => ({
          body: { devices: [{ id: "d_9", provider: "relay", name: "Pixel 9", created_at: 1, last_ok_at: 0 }] },
        }),
        "GET /api/v1/notifications": () => ({ body: { items } }),
        "POST /api/v1/notifications/test": () => {
          items.push({ id: "n_1", device: "d_9", status: "failed", error: "push relay answered 503: ", created_at: Date.now() });
          return { status: 503, body: { error: { kind: "unavailable", message: "no device received the test notification" } } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    expect(await screen.findByText("Phone app · nothing delivered yet")).toBeTruthy();
    expect(screen.queryByText(/Last one failed/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Test all devices" }));
    expect(await screen.findByText("Last one failed just now. The push service had a problem of its own.")).toBeTruthy();
    expect(screen.getByText("No device received the test notification.")).toBeTruthy();
  });

  it("stays off and says why when the server can't send to this browser", async () => {
    stubPush();
    const message = "this server can't send notifications to this browser: push.example is not a known push service";
    const { services } = makeServices(
      settingsRoutes({ "POST /api/v1/devices": () => ({ status: 400, body: { error: { kind: "invalid", message, fix: "use Chrome" } } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    const sw = await screen.findByRole("switch", { name: "Browser notifications" });
    fireEvent.click(sw);
    expect(await screen.findByText(/This server can't send notifications to this browser/)).toBeTruthy();
    expect(sw.getAttribute("aria-checked")).toBe("false");
  });

  it("says in plain words that a private window can't turn notifications on", async () => {
    stubPush(async () => {
      throw new DOMException("Registration failed - permission denied", "NotAllowedError");
    });
    const { services, f } = makeServices(
      settingsRoutes({ "GET /api/v1/push/config": () => ({ body: { providers: ["webpush"], vapid_public_key: "BAEC" } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    fireEvent.click(await screen.findByRole("switch", { name: "Browser notifications" }));
    expect(await screen.findByText(/They don't work in a private window\./)).toBeTruthy();
    expect(screen.queryByText(/Registration failed/)).toBeNull();
    expect(f.of("POST", "/api/v1/devices")).toHaveLength(0);
  });

  it("says what to do first when a test is asked for with no device on, and where a test went when this browser is off", async () => {
    stubPush();
    let devices: unknown[] = [];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/devices": () => ({ body: { devices } }),
        "POST /api/v1/notifications/test": () => ({}),
      }),
    );
    const { unmount } = renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Test all devices" }));
    expect(await screen.findByText(/No device has notifications on yet\./)).toBeTruthy();
    expect(f.of("POST", "/api/v1/notifications/test")).toHaveLength(0);
    unmount();

    devices = [{ id: "d_9", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    await screen.findByText("Phone app · nothing delivered yet");
    fireEvent.click(screen.getByRole("button", { name: "Test all devices" }));
    expect(await screen.findByText("Sent to your other devices. This browser has notifications off.")).toBeTruthy();
    expect(f.of("POST", "/api/v1/notifications/test")).toHaveLength(1);
  });

  it("takes a device that is already gone off the list, without an error", async () => {
    stubPush();
    let devices = [{ id: "d_9", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/devices": () => ({ body: { devices } }),
        "DELETE /api/v1/devices/d_9": () => {
          devices = [];
          return { status: 404, body: { error: { kind: "not_found", message: "no device d_9" } } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Remove Pixel 6a" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("Pixel 6a no longer gets notifications")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Remove Pixel 6a" })).toBeNull());
  });

  it("removes another device", async () => {
    stubPush();
    let devices = [{ id: "d_9", provider: "expo", name: "Pixel 6a", created_at: 1, last_ok_at: 0 }];
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/devices": () => ({ body: { devices } }),
        "DELETE /api/v1/devices/d_9": () => {
          devices = [];
          return {};
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "notifications" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Remove Pixel 6a" }));
    expect(f.of("DELETE", "/api/v1/devices/d_9")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/devices/d_9")).toHaveLength(1));
    expect(await screen.findByText("Pixel 6a no longer gets notifications")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Remove Pixel 6a" })).toBeNull());
  });
});
