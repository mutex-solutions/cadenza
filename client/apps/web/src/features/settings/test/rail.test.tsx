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
    expect(await screen.findByText("There's no page at /settings/nope.")).toBeTruthy();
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
});
