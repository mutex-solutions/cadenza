import { screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import styles from "../settings.css?inline";
import { SettingsNav } from "../SettingsNav.tsx";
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
  it("distinguishes same-name sources in the wide rail", () => {
    const sheet = document.createElement("style");
    sheet.textContent = styles;
    document.head.append(sheet);
    try {
      const others = ["one.test", "two.test", "three.test"].map((id, i) => ({ id, url: `https://${id}`, name: i === 2 ? "Home" : "Work" }));
      renderWith(
        <div className="set-page wide">
          <SettingsNav groups={[]} current={null} others={others} />
        </div>,
        makeServices({}).services,
      );
      for (const { id } of others.slice(0, 2)) expect(getComputedStyle(screen.getByText(id)).display).not.toBe("none");
      expect(getComputedStyle(screen.getByText("three.test")).display).toBe("none");
    } finally {
      sheet.remove();
    }
  });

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
    expect(await screen.findByRole("heading", { name: "Devices", level: 1 })).toBeTruthy();
    await waitFor(() => expect(location.pathname + location.search).toBe("/settings/clients?pair=AB12"));
  });

  it("on a phone lists the sections, and a section opens alone with Back to the list", async () => {
    phone();
    const { services } = makeServices(settingsRoutes());
    const view = renderWith(<SettingsPage params={{}} />, services);
    expect(await screen.findByRole("link", { name: /^Devices/ })).toBeTruthy();
    expect(screen.queryByRole("heading", { level: 1, name: "Appearance" })).toBeNull();
    view.unmount();

    renderWith(<SettingsPage params={{ "*": "keyboard" }} />, services);
    expect(await screen.findByRole("heading", { name: "Keyboard", level: 1 })).toBeTruthy();
    expect(screen.queryByRole("navigation", { name: "Settings sections" })).toBeNull();
    expect(screen.getByRole("link", { name: "Settings" }).getAttribute("href")).toBe("/settings");
  });

  it.each([
    ["clients", "local", "CLIs"],
    ["clients", "public", "Phones"],
    ["sharing", "public", "Public pages"],
    ["people", "public", "Blocked"],
  ])("skips no heading level in %s in %s mode", async (section, mode, last) => {
    const empty = {
      "GET /api/v1/auth/devices": () => ({ body: { devices: [] } }),
      "GET /api/v1/share-hosts": () => ({ body: { hosts: [] } }),
      "GET /api/v1/host-keys": () => ({ body: { keys: [] } }),
    };
    const mai = { id: "p1", handle: "mai", name: "Mai", server: "c.test" };
    const people = { handle: "long", who_can_send: "approve", contacts: [mai], blocked: [mai], sent_to: [mai] };
    const version = { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, mode };
    const { services } = makeServices(
      settingsRoutes({ ...empty, "GET /api/v1/people": () => ({ body: people }), "GET /api/v1/version": () => ({ body: version }) }),
    );
    renderWith(<SettingsPage params={{ "*": section }} />, services);
    await screen.findByRole("heading", { name: last });
    // A label that repeats the title is hidden, so what comes after it follows the title.
    const levels = [...document.querySelectorAll(".set-pane :is(h1, h2, h3, h4):not(.set-same)")].map((h) => Number(h.tagName[1]));
    expect(levels.length).toBeGreaterThan(1);
    levels.forEach((level, i) => expect(level - (levels[i - 1] ?? 0)).toBeLessThanOrEqual(1));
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
