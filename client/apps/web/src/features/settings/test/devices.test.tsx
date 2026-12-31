import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, onTestFinished, vi } from "vitest";
import { S } from "@cadenza/strings";
import { trustedDevicePref } from "../../../app/prefs.ts";
import { makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const version = (mode: string) => () => ({
  body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, mode },
});

function localRoutes(over: Routes = {}): Routes {
  return settingsRoutes({
    "GET /api/v1/version": version("local"),
    "GET /api/v1/trusted-devices": () => ({ body: { devices: [{ id: "td_1", name: "Galaxy Z Fold 8", created_at: 1, last_seen_at: 1 }] } }),
    "GET /api/v1/trusted-devices/requests": () => ({
      body: { requests: [{ id: "dr_1", name: "Pixel 9 (Chrome)", code: "KQ7-4XM", created_at: 1, expires: 9e12 }] },
    }),
    ...over,
  });
}

describe("Settings → Phones and browsers", () => {
  it("lists a Local device without Remove when this browser cannot sign it out", async () => {
    const devices = [{ id: "td_1", name: "Laptop", created_at: 1, last_seen_at: 1, end_refused: true }];
    const { services } = makeServices(localRoutes({ "GET /api/v1/trusted-devices": () => ({ body: { devices } }) }));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    expect(await screen.findByText("Laptop")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Remove Laptop" })).toBeNull();
    expect(screen.getByText(S.settings.removesOnlyOwn)).toBeTruthy();
  });

  it("in Public mode lists who is signed in and approves a new one by its code, with no list of trusted devices", async () => {
    const signedIn = {
      id: "d1",
      name: "Chrome on macOS",
      kind: "browser",
      method: "passkey",
      current: true,
      created_at: 1,
      last_used_at: 1,
    };
    const { services, f } = makeServices(
      settingsRoutes({ "GET /api/v1/version": version("public"), "GET /api/v1/auth/devices": () => ({ body: { devices: [signedIn] } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const devices = await screen.findByRole("region", { name: "Devices" });
    expect(await within(devices).findByRole("button", { name: "Approve device" })).toBeTruthy();
    expect(await within(devices).findByText(/^Chrome on macOS · /)).toBeTruthy();
    expect(await within(devices).findByRole("list", { name: "Phones" })).toBeTruthy();
    expect(within(devices).getByRole("heading", { name: "CLIs" })).toBeTruthy();
    expect(within(devices).queryByText(/^Local mode has no accounts/)).toBeNull();
    expect(f.of("GET", "/api/v1/trusted-devices")).toHaveLength(0);
  });

  it("lists approved devices and removes one after asking", async () => {
    let removed = false;
    const { services } = makeServices(localRoutes({ "DELETE /api/v1/trusted-devices/td_1": () => ((removed = true), {}) }));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const devices = await screen.findByRole("region", { name: "Devices" });
    expect(await within(devices).findByText("Galaxy Z Fold 8")).toBeTruthy();
    fireEvent.click(within(devices).getByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    const ask = await screen.findByRole("dialog", { name: "Remove Galaxy Z Fold 8?" });
    expect(ask.textContent).toContain("It will be signed out. To use it again, approve it again.");
    expect(removed).toBe(false);
    fireEvent.click(within(ask).getByRole("button", { name: "Remove" }));
    await waitFor(() => expect(removed).toBe(true));
    expect(await screen.findByText("Removed Galaxy Z Fold 8. It's signed out")).toBeTruthy();
  });

  it("shows a retryable error instead of an empty device list", async () => {
    let fail = true;
    const { services } = makeServices(
      localRoutes({
        "GET /api/v1/trusted-devices": () =>
          fail ? { status: 500, body: { error: { kind: "internal", message: "devices down" } } } : { body: { devices: [] } },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const section = await screen.findByRole("region", { name: "Devices" });
    expect(await within(section).findByText("Devices down.")).toBeTruthy();
    fail = false;
    fireEvent.click(within(section).getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(within(section).queryByText("Devices down.")).toBeNull());
    expect(within(section).getByText("This browser")).toBeTruthy();
  });

  it("shows a waiting device in Devices itself, with its whole code, and approves it there", async () => {
    const { services, f } = makeServices(
      localRoutes({
        "POST /api/v1/trusted-devices/approve": () => ({ body: { id: "td_2", name: "Pixel 9 (Chrome)", created_at: 2, last_seen_at: 2 } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const section = await screen.findByRole("region", { name: "Devices" });
    const code = await within(section).findByText("KQ7-4XM");
    expect(code.className).toContain("set-req-code");
    expect(within(section).getByText("K Q 7, 4 X M")).toBeTruthy();
    expect(within(section).getByText(/wants to connect\./).className).toBe("set-wrap");
    expect(within(section).getByText("Only approve a device you have in your hand. It gets the same access you have.")).toBeTruthy();
    fireEvent.click(within(section).getByRole("button", { name: "Approve Pixel 9 (Chrome)" }));
    expect(await screen.findByText("Pixel 9 (Chrome) is approved")).toBeTruthy();
    expect(f.calls.find((c) => c.url.endsWith("/api/v1/trusted-devices/approve"))?.body).toEqual({ code: "KQ7-4XM" });
    await waitFor(() => expect(within(section).queryByText("KQ7-4XM")).toBeNull());
  });

  it("lists an approved device once it has collected its approval, with no reload", async () => {
    vi.useFakeTimers({ toFake: ["setInterval", "clearInterval"] });
    onTestFinished(() => void vi.useRealTimers());
    const first = { id: "td_1", name: "Galaxy Z Fold 8", created_at: 1, last_seen_at: 1 };
    const approved = { id: "td_2", name: "Pixel 9 (Chrome)", created_at: 2, last_seen_at: 2 };
    let collected = false;
    const { services } = makeServices(
      localRoutes({
        "GET /api/v1/trusted-devices": () => ({ body: { devices: collected ? [first, approved] : [first] } }),
        "POST /api/v1/trusted-devices/approve": () => ({ body: approved }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const approve = await screen.findByRole("button", { name: "Approve Pixel 9 (Chrome)" });
    // The notice can appear before React runs the effect that starts polling.
    const poll = vi.spyOn(globalThis, "setInterval");
    fireEvent.click(approve);
    expect(await screen.findByText("Pixel 9 (Chrome) is approved")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Remove Pixel 9 (Chrome)" })).toBeNull();
    await vi.waitFor(() => expect(poll).toHaveBeenCalledWith(expect.any(Function), 2000));
    poll.mockRestore();
    collected = true;
    act(() => void vi.advanceTimersByTime(2000));
    expect(await screen.findByRole("button", { name: "Remove Pixel 9 (Chrome)" })).toBeTruthy();
  });

  it("follows a phone that another tab approved or removed", async () => {
    const phone = { id: "td_2", name: "Pixel 9", kind: "phone", created_at: 2, last_seen_at: 2 };
    let list: object[] = [];
    const { services } = makeServices(localRoutes({ "GET /api/v1/trusted-devices": () => ({ body: { devices: list } }) }));
    const listeners = new Set<Parameters<typeof services.onChange>[0]>();
    const onChange: typeof services.onChange = (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    };
    const changed = () => act(() => listeners.forEach((f) => f({ kind: "device.changed" } as Parameters<typeof f>[0])));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, { ...services, onChange });
    expect(await screen.findByText("No phone yet.")).toBeTruthy();
    list = [phone];
    changed();
    expect(await screen.findByRole("button", { name: "Remove Pixel 9" })).toBeTruthy();
    list = [];
    changed();
    expect(await screen.findByText("No phone yet.")).toBeTruthy();
  });

  it("takes a device that is already gone off the list, without an error", async () => {
    let gone = false;
    const { services } = makeServices(
      localRoutes({
        "GET /api/v1/trusted-devices": () => ({
          body: { devices: gone ? [] : [{ id: "td_1", name: "Galaxy Z Fold 8", created_at: 1, last_seen_at: 1 }] },
        }),
        "DELETE /api/v1/trusted-devices/td_1": () => {
          gone = true;
          return { status: 404, body: { error: { kind: "not_found", message: "no device td_1" } } };
        },
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Remove Galaxy Z Fold 8" }));
    fireEvent.click(within(await screen.findByRole("dialog")).getByRole("button", { name: "Remove" }));
    expect(await screen.findByText("Removed Galaxy Z Fold 8. It's signed out")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Remove Galaxy Z Fold 8" })).toBeNull());
    expect(screen.queryByText(/no device/i)).toBeNull();
  });

  it("denies a waiting device from Devices", async () => {
    const { services, f } = makeServices(localRoutes({ "POST /api/v1/trusted-devices/deny": () => ({}) }));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Deny Pixel 9 (Chrome)" }));
    expect(await screen.findByText("Denied. Pixel 9 (Chrome) can't connect")).toBeTruthy();
    expect(f.calls.some((c) => c.url.endsWith("/api/v1/trusted-devices/deny"))).toBe(true);
  });

  it("lists the same waiting device in Approve device and approves it there", async () => {
    const { services } = makeServices(
      localRoutes({
        "POST /api/v1/trusted-devices/approve": () => ({ body: { id: "td_2", name: "Pixel 9 (Chrome)", created_at: 2, last_seen_at: 2 } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    const dialog = await screen.findByRole("dialog", { name: "Approve device" });
    expect(await within(dialog).findByText("KQ7-4XM")).toBeTruthy();
    fireEvent.click(within(dialog).getByRole("button", { name: "Approve Pixel 9 (Chrome)" }));
    expect(await screen.findByText("Pixel 9 (Chrome) is approved")).toBeTruthy();
    expect(screen.queryByRole("dialog", { name: "Approve device" })).toBeNull();
  });

  it("lists this browser, never No devices yet", async () => {
    const { services } = makeServices(localRoutes({ "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }) }));
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const section = await screen.findByRole("region", { name: "Devices" });
    expect(await within(section).findByText("This browser")).toBeTruthy();
    expect(within(section).getByText("Signed in now")).toBeTruthy();
    expect(within(section).queryByText(/No devices yet/)).toBeNull();
  });

  it("keeps This browser, signed in with the password, once another device is approved", async () => {
    const { services } = makeServices(localRoutes());
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const section = await screen.findByRole("region", { name: "Devices" });
    expect(await within(section).findByText(/^Galaxy Z Fold 8/)).toBeTruthy();
    expect(within(section).getByText("This browser")).toBeTruthy();
    expect(within(section).getByText("Signed in now")).toBeTruthy();
  });

  it("names its own approved row This browser", async () => {
    trustedDevicePref.set("td_1");
    const { services } = makeServices(localRoutes());
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    const section = await screen.findByRole("region", { name: "Devices" });
    expect(await within(section).findByText(/^Galaxy Z Fold 8 · Approved/)).toBeTruthy();
    expect(within(section).getAllByText("This browser")).toHaveLength(1);
    expect(within(section).queryByText("Signed in now")).toBeNull();
    trustedDevicePref.set("");
  });

  it("approves a typed code and shows a wrong one's error", async () => {
    const { services } = makeServices(
      localRoutes({
        "GET /api/v1/trusted-devices/requests": () => ({ body: { requests: [] } }),
        "POST /api/v1/trusted-devices/approve": () => ({
          status: 404,
          body: { error: { kind: "not_found", message: "No device shows that code" } },
        }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    expect(await screen.findByText("Waiting for the new device…")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Or type the code"), { target: { value: "AAA-111" } });
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText("No device shows that code.")).toBeTruthy();
  });
});
