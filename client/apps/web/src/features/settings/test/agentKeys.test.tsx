import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { heardFeatures, readVersion } from "@cadenza/app-state";
import { ServicesProvider } from "../../../app/services.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

function open(baseUrl: string, features: string[] | undefined, section = "") {
  const { services, f } = makeServices(
    settingsRoutes({
      "GET /api/v1/me": () => ({ body: { owner_id: "o_1", role: "owner", email: "lan@example.com", name: "Lan", mode: "local" } }),
      "GET /api/v1/version": () => ({ body: { server: "1.2.3", api: 1, mode: "local", setup_needed: false, features } }),
      "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }),
    }),
  );
  services.client = { ...services.client, baseUrl };
  renderWith(<SettingsPage params={{ "*": section }} />, services);
  return f;
}

const https = "https://cadenza.example.com";
const row = () => screen.queryByRole("link", { name: /Keys for agents/ });

// Its screens are only on their own page.
beforeEach(() => history.replaceState(null, "", "/settings/agent-keys"));
afterEach(() => history.replaceState(null, "", "/"));

describe("keys for agents in Settings", () => {
  it.each<[string, string, string[] | undefined]>([
    ["the server has them switched off", https, ["share"]],
    ["the server is an older one", https, undefined],
    ["the server has no HTTPS", "http://cadenza.example.com", ["agent-keys-v2"]],
  ])("have no row and an unknown address when %s", async (_name, url, features) => {
    open(url, features, "agent-keys");
    expect(await screen.findByText(/\/settings\/agent-keys/)).toBeTruthy();
    expect(row()).toBeNull();
    expect(screen.queryByRole("heading", { name: "Keys for agents" })).toBeNull();
  });

  it("have no row beside the other sections either", async () => {
    open(https, ["share"], "server");
    expect(await screen.findByRole("link", { name: /^Server/ })).toBeTruthy();
    expect(row()).toBeNull();
  });

  it("drops the open section when a replacement source answers 404", async () => {
    const page = (baseUrl: string, status: number) => {
      const { services } = makeServices(
        settingsRoutes({
          "GET /api/v1/version": () => (status === 200 ? { body: { mode: "local", features: ["agent-keys-v2"] } } : { status }),
        }),
      );
      services.client = { ...services.client, baseUrl };
      return services;
    };
    const section = <SettingsPage params={{ "*": "agent-keys" }} />;
    const view = renderWith(section, page(https, 200));
    expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
    await act(async () => {
      view.rerender(<ServicesProvider value={page("https://other.example.com", 404)}>{section}</ServicesProvider>);
    });
    expect(row()).toBeNull();
    expect(screen.queryByRole("heading", { name: "Keys for agents" })).toBeNull();
  });

  it("shows nothing of the last source's while another one hasn't answered yet", async () => {
    const at = (baseUrl: string, version: () => unknown) => {
      const { services } = makeServices(settingsRoutes({}));
      const { call } = services.client;
      const answers = (name: string, ...rest: unknown[]) =>
        name === "version" ? version() : (call as (...a: unknown[]) => unknown)(name, ...rest);
      services.client = { ...services.client, baseUrl, call: answers as typeof call };
      return services;
    };
    const section = <SettingsPage params={{ "*": "agent-keys" }} />;
    const view = renderWith(
      section,
      at(https, async () => ({ mode: "local", features: ["agent-keys-v2"] })),
    );
    expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
    const silent = at("https://other.example.com", () => new Promise(() => undefined));
    await act(async () => view.rerender(<ServicesProvider value={silent}>{section}</ServicesProvider>));
    expect(row()).toBeNull();
    expect(screen.queryByRole("heading", { name: "Keys for agents" })).toBeNull();
  });

  it("reads a request once the server offers keys, and says that the address is unknown once it has none", async () => {
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/version": () => ({ body: { mode: "local", features: ["agent-keys-v2"] } }),
        "GET /api/v1/key-requests/kr_1": () => ({ status: 404, body: { error: { kind: "not_found", message: "no such request" } } }),
      }),
    );
    services.client = { ...services.client, baseUrl: https };
    renderWith(<SettingsPage params={{ "*": "agent-keys/kr_1" }} />, services);
    expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
    expect(await screen.findByText("This request isn’t there any more.")).toBeTruthy();
    expect(f.calls.some((c) => c.url.endsWith("/api/v1/key-requests/kr_1"))).toBe(true);
    await act(async () => heardFeatures(services.client, []));
    expect(screen.getByText(/\/settings\/agent-keys/)).toBeTruthy();
  });

  it.each<[string, string[], string[] | null, boolean]>([
    ["has no row when a newer answer took the keys back", ["agent-keys-v2"], [], false],
    ["has no row when a newer question got no answer", ["agent-keys-v2"], null, false],
    ["has the row when a newer answer offers them again", [], ["agent-keys-v2"], true],
  ])("%s while its own question was under way", async (_name, late, newer, there) => {
    const { services } = makeServices(settingsRoutes({}));
    const { call } = services.client;
    let release!: () => void;
    const waits = new Promise<void>((done) => (release = done));
    let asked = 0;
    const version = async () => {
      if (!asked++) return waits.then(() => ({ mode: "local", features: late }));
      if (!newer) throw new Error("404");
      return { mode: "local", features: newer };
    };
    const answers = (name: string, ...rest: unknown[]) =>
      name === "version" ? version() : (call as (...a: unknown[]) => unknown)(name, ...rest);
    services.client = { ...services.client, baseUrl: https, call: answers as typeof call };
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    await act(async () => {
      await readVersion(services.client).catch(() => undefined);
      release();
    });
    expect(await screen.findByRole("link", { name: /^Server/ })).toBeTruthy();
    if (there) expect(await screen.findByRole("link", { name: /Keys for agents/ })).toBeTruthy();
    else {
      // Its screens have loaded by now if it was taken for a yes.
      await act(async () => void (await import("../../keys/KeySettings.tsx")));
      expect(row()).toBeNull();
    }
  });

  it("closes an open section when the same server stops naming keys", async () => {
    let features = ["agent-keys-v2"];
    const { services } = makeServices(settingsRoutes({ "GET /api/v1/version": () => ({ body: { mode: "local", features } }) }));
    services.client = { ...services.client, baseUrl: https };
    renderWith(<SettingsPage params={{ "*": "agent-keys" }} />, services);
    expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
    features = [];
    await act(async () => {
      const version = await services.client.call("version");
      heardFeatures(services.client, version.features);
    });
    expect(row()).toBeNull();
    expect(screen.queryByRole("heading", { name: "Keys for agents" })).toBeNull();
  });

  it("drops the keys row when the device dialog learns that the server stopped offering keys", async () => {
    let features = ["agent-keys-v2"];
    const { services } = makeServices(
      settingsRoutes({
        "GET /api/v1/version": () => ({ body: { mode: "local", features, discovery: { on: !features.length } } }),
        "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }),
        "GET /api/v1/trusted-devices/requests": () => ({ body: { requests: [] } }),
      }),
    );
    services.client = { ...services.client, baseUrl: https };
    renderWith(<SettingsPage params={{ "*": "clients" }} />, services);
    expect(await screen.findByRole("link", { name: /Keys for agents/ })).toBeTruthy();
    features = [];
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    expect(await screen.findByText(/LAN discovery is on/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    expect(row()).toBeNull();
  });

  it("open from their row where the server offers them", async () => {
    open(https, ["agent-keys-v2"], "agent-keys/m_1");
    expect(await screen.findByRole("heading", { name: "Keys for agents" })).toBeTruthy();
    expect(row()?.getAttribute("href")).toBe("/settings/agent-keys");
    expect(await screen.findByRole("radiogroup", { name: "Show" })).toBeTruthy();
  });
});
