import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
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
  it("is hidden in Public mode", async () => {
    const { services } = makeServices(settingsRoutes({ "GET /api/v1/version": version("public") }));
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByText("1.2.3 · API 1")).toBeTruthy();
    expect(screen.queryByRole("region", { name: "Phones and browsers" })).toBeNull();
  });

  it("lists approved devices and removes one", async () => {
    let removed = false;
    const { services } = makeServices(localRoutes({ "DELETE /api/v1/trusted-devices/td_1": () => ((removed = true), {}) }));
    renderWith(<SettingsPage params={{}} />, services);
    const devices = await screen.findByRole("region", { name: "Phones and browsers" });
    expect(await within(devices).findByText("Galaxy Z Fold 8")).toBeTruthy();
    fireEvent.click(within(devices).getByRole("button", { name: "Remove Galaxy Z Fold 8" }));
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
    renderWith(<SettingsPage params={{}} />, services);
    const section = await screen.findByRole("region", { name: "Phones and browsers" });
    expect(await within(section).findByText("Devices down.")).toBeTruthy();
    expect(within(section).queryByText("No devices yet.")).toBeNull();
    fail = false;
    fireEvent.click(within(section).getByRole("button", { name: "Try again" }));
    expect(await within(section).findByText("No devices yet.")).toBeTruthy();
  });

  it("approves a waiting device by its code", async () => {
    const { services, f } = makeServices(
      localRoutes({
        "POST /api/v1/trusted-devices/approve": () => ({ body: { id: "td_2", name: "Pixel 9 (Chrome)", created_at: 2, last_seen_at: 2 } }),
      }),
    );
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Connect a phone or browser" }));
    expect(await screen.findByText("KQ7-4XM")).toBeTruthy();
    fireEvent.click(screen.getAllByRole("button", { name: "Approve" })[0]!);
    expect(await screen.findByText("Pixel 9 (Chrome) is connected")).toBeTruthy();
    expect(f.calls.find((c) => c.url.endsWith("/api/v1/trusted-devices/approve"))?.body).toEqual({ code: "KQ7-4XM" });
  });

  it("denies a waiting device", async () => {
    const { services, f } = makeServices(localRoutes({ "POST /api/v1/trusted-devices/deny": () => ({}) }));
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Connect a phone or browser" }));
    fireEvent.click(await screen.findByRole("button", { name: "Deny" }));
    expect(await screen.findByText("Denied. Pixel 9 (Chrome) can't connect")).toBeTruthy();
    expect(f.calls.some((c) => c.url.endsWith("/api/v1/trusted-devices/deny"))).toBe(true);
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
    renderWith(<SettingsPage params={{}} />, services);
    fireEvent.click(await screen.findByRole("button", { name: "Connect a phone or browser" }));
    expect(await screen.findByText("Waiting for the new device…")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Or type the code"), { target: { value: "AAA-111" } });
    fireEvent.click(screen.getByRole("button", { name: "Approve" }));
    expect(await screen.findByText("No device shows that code.")).toBeTruthy();
  });
});
