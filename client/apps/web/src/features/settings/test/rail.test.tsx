import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

afterEach(() => {
  vi.unstubAllGlobals();
  history.replaceState(null, "", "/");
});

function phone() {
  vi.stubGlobal("matchMedia", (q: string) => ({ matches: q.includes("max-width"), addEventListener() {}, removeEventListener() {} }));
}

const rail = () => screen.getByRole("navigation", { name: "Settings sections" });

describe("Settings rail", () => {
  it("on a wide window opens the first section beside the rail and marks it", async () => {
    const { services } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByRole("heading", { name: "Appearance", level: 1 })).toBeTruthy();
    const link = within(rail()).getByRole("link", { name: /^Appearance/ });
    expect(link.getAttribute("aria-current")).toBe("page");
    expect(
      within(rail())
        .getByRole("link", { name: /^Sharing/ })
        .getAttribute("href"),
    ).toBe("/settings/sharing");
  });

  it("shows a missing page instead of Appearance for an unknown section", async () => {
    renderWith(<SettingsPage params={{ "*": "nope" }} />, makeServices(settingsRoutes()).services);
    expect(await screen.findByRole("heading", { level: 1, name: "There's no page at /settings/nope." })).toBeTruthy();
  });

  it("sends an old link to the section's own address", async () => {
    history.replaceState(null, "", "/settings/machines?pair=AB12");
    const { services } = makeServices(settingsRoutes());
    renderWith(<SettingsPage params={{ "*": "machines" }} />, services);
    expect(await screen.findByRole("heading", { name: "Clients", level: 1 })).toBeTruthy();
    await waitFor(() => expect(location.pathname + location.search).toBe("/settings/clients?pair=AB12"));
  });

  it("on a phone lists the sections, and a section opens alone with Back to the list", async () => {
    phone();
    const { services } = makeServices(settingsRoutes());
    const view = renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByRole("link", { name: /^Clients/ })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 1, name: "Appearance" })).toBeNull();
    view.unmount();

    renderWith(<SettingsPage params={{ "*": "keyboard" }} />, services);
    expect(await screen.findByRole("heading", { name: "Keyboard", level: 1 })).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "Settings sections" })).toBeNull();
    expect(screen.getByRole("link", { name: "Settings" }).getAttribute("href")).toBe("/settings");
  });

  it("in Local mode leaves out the servers that publish here: a Local server holds no public copies", async () => {
    const keys = { "GET /api/v1/host-keys": () => ({ body: { keys: [{ id: "hk1", label: "vm2", created_at: 0 }] } }) };
    const hosts = { "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }) };
    const version = (mode: string) => ({
      "GET /api/v1/version": () => ({
        body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, mode },
      }),
    });
    const pub = makeServices(settingsRoutes({ ...keys, ...hosts, ...version("public") }));
    const view = renderWith(<SettingsPage params={{ "*": "sharing" }} />, pub.services);
    expect(await screen.findByRole("heading", { name: "Sources that share here" })).toBeTruthy();
    view.unmount();

    const local = makeServices(settingsRoutes({ ...keys, ...hosts, ...version("local") }));
    renderWith(<SettingsPage params={{ "*": "sharing" }} />, local.services);
    expect(await screen.findByRole("heading", { name: "Sharing", level: 1 })).toBeTruthy();
    await waitFor(() => expect(local.f.of("GET", "/api/v1/version")).not.toHaveLength(0));
    await new Promise((r) => setTimeout(r, 0));
    expect(screen.queryByRole("heading", { name: "Sources that share here" })).toBeNull();
  });
});
