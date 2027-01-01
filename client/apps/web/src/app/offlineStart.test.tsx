// The app opened while its server is away: what this browser kept shows, only to who kept it, and goes on by itself.
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { memoryStorage } from "@cadenza/app-transport";
import { beforeEach, describe, expect, it } from "vitest";
import { shared } from "../features/sharing/fixtures.ts";
import { App } from "./App.tsx";
import { ACCOUNT_KEY, SIGNED_IN } from "./kept.ts";
import { fakeFetch, libItem, libPage, makeServices, renderWith, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";
import { words } from "./unsentStore.ts";

const refused = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
const routes: Routes = {
  "GET /api/v1/version": () => ({
    body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false, mode: "local", web_sources: true },
  }),
  "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
  "GET /api/v1/me": () => ({ body: { owner_id: "o" } }),
  "GET /api/v1/events": () => ({ body: { events: [], last: 1 } }),
  "GET /api/v1/threads": () => ({ body: { threads: [] } }),
  "GET /api/v1/library": () => libPage([libItem("t1", { title: "Saved plan" })]),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
};

/** One browser and one server: each `open` is a new page, with what the browser keeps. */
function browser() {
  const storage = memoryStorage();
  const at = { away: false, routes };
  const fetch = ((input, init) =>
    at.away ? Promise.reject(new TypeError("Failed to fetch")) : fakeFetch(at.routes).fetch(input, init)) as typeof globalThis.fetch;
  const open = () => {
    cleanup();
    const { services } = makeServices({}, { fetch, storage, pollMs: 10 });
    renderWith(<App />, services);
    return services;
  };
  const kept = () => storage.dump()["library:v1"];
  return { at, open, kept, storage };
}

const row = () => screen.findByRole("link", { name: /^Saved plan/ });
const away = () => screen.findAllByText(/Can't reach the/);

beforeEach(() => history.replaceState(null, "", "/"));

describe("the app opened while its server is away", () => {
  it("shows the library it saw last and that the server is away, without a heading for share requests", async () => {
    const b = browser();
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.away = true;
    b.open();
    expect(await row()).toBeTruthy();
    expect(screen.getByText("Can't reach the server. Showing what was loaded before.")).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Share requests" })).toBeNull();
  });

  it("shows a drawing that only this browser has, also when it saw nothing else in the library", async () => {
    const b = browser();
    b.at.routes = { ...routes, "GET /api/v1/library": () => libPage([]) };
    b.open();
    await screen.findByText("Nothing here yet.");
    words.keep("home", "drawing", "new", JSON.stringify({ title: "Train map", scene: { elements: [], files: {} } }));
    b.at.away = true;
    b.open();
    expect(await screen.findByRole("button", { name: "Train map, not saved" })).toBeTruthy();
    expect(await away()).toBeTruthy();
  });

  it("does the same when the server answers but its database is away, and goes on once it is back", async () => {
    const b = browser();
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    const words = { kind: "unavailable", message: "the server's database is not available right now", reason: "database_away" };
    const noDatabase = () => ({ status: 503, body: { error: words } });
    b.at.routes = Object.fromEntries(Object.keys(routes).map((r) => [r, r.endsWith("/version") ? routes[r]! : noDatabase]));
    b.open();
    expect(await row()).toBeTruthy();
    expect(screen.queryByText("Can't open Cadenza")).toBeNull();
    b.at.routes = { ...routes, "GET /api/v1/library": () => libPage([libItem("t1", { title: "Saved plan, changed" })]) };
    expect(await screen.findByText(/Saved plan, changed|new (or changed )?artifact/)).toBeTruthy();
  });

  it("goes on by itself when the server is back, and learns then what the server is", async () => {
    const b = browser();
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.away = true;
    const services = b.open();
    const saved = await row();
    expect(services.sources.getState().enabled).toBe(false);
    b.at.routes = {
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t2", { title: "New plan" }), libItem("t1", { title: "Saved plan" })]),
      "GET /api/v1/shared": () => ({ body: { items: [shared()] } }),
    };
    b.at.away = false;
    const show = await screen.findByRole("button", { name: /1 new (or changed )?artifact\. Show/ });
    expect(screen.queryByRole("link", { name: /^New plan/ })).toBeNull();
    expect((await row()) === saved).toBe(true);
    fireEvent.click(show);
    expect((await row()) === saved).toBe(true);
    expect(await screen.findByRole("link", { name: /^New plan/ })).toBeTruthy();
    expect(await screen.findByRole("heading", { name: "Share requests" })).toBeTruthy();
    expect(screen.queryByText("Can't reach the server. Showing what was loaded before.")).toBeNull();
    await waitFor(() => expect(services.sources.getState().enabled).toBe(true));
  });

  it("reads the library again, once, when only its first read got no answer", async () => {
    let asked = 0;
    const { services } = makeServices(
      {
        ...routes,
        // Nothing changed on this server yet, so following its changes is no reason to read again.
        "GET /api/v1/events": () => ({ body: { events: [], last: 0 } }),
        "GET /api/v1/library": () => {
          if (++asked === 1) throw new TypeError("Failed to fetch");
          return libPage([libItem("t1", { title: "Saved plan" })]);
        },
      },
      { pollMs: 10 },
    );
    renderWith(<App />, services);
    expect(await row()).toBeTruthy();
    expect(screen.queryByText("Can't reach the server. Showing what was loaded before.")).toBeNull();
    expect(asked).toBe(2);
  });

  const heading = { name: "Keys for agents" };
  const offered = { body: { mode: "local", features: ["agent-keys-v3"] } };

  async function openKeys(section = "agent-keys") {
    localStorage.setItem(SIGNED_IN, "mark");
    localStorage.setItem(ACCOUNT_KEY, "o");
    history.replaceState(null, "", `/settings/${section}`);
    // The shell starts offline. By the time Settings asks, the server answers again.
    let version: Routes[string] = () => {
      version = () => offered;
      throw new TypeError("Failed to fetch");
    };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/version": (call) => version(call),
      "GET /api/v1/trusted-devices": () => ({ body: { devices: [] } }),
      "GET /api/v1/trusted-devices/requests": () => ({ body: { requests: [] } }),
    });
    services.client = { ...services.client, baseUrl: "https://cadenza.example.com" };
    const listeners = new Set<() => void>();
    services.onChange = (tell) => {
      listeners.add(tell);
      return () => listeners.delete(tell);
    };
    renderWith(<App />, services);
    expect(await screen.findByRole("link", { name: /Keys for agents/ })).toBeTruthy();
    return {
      answer: (next: Routes[string]) => (version = next),
      reconnect: () => Promise.all(Array.from(listeners, (tell) => tell())),
    };
  }

  it("closes the open keys section when reconnect gets a 404 for the server version", async () => {
    const app = await openKeys();
    expect(await screen.findByRole("heading", heading)).toBeTruthy();
    let missing = false;
    app.answer(() => {
      missing = true;
      return { status: 404, body: { error: { kind: "not_found", message: "Unknown call" } } };
    });
    await act(async () => {
      await app.reconnect();
    });
    expect(missing).toBe(true);
    expect(screen.queryByRole("heading", heading)).toBeNull();
  });

  it("does not restore the keys row on a late reconnect answer after the device dialog removed it", async () => {
    const app = await openKeys("clients");
    let release!: () => void;
    const gate = new Promise<void>((done) => (release = done));
    let started = false;
    app.answer(async () => {
      started = true;
      await gate;
      return offered;
    });
    const pending = app.reconnect();
    await waitFor(() => expect(started).toBe(true));
    app.answer(() => ({ body: { mode: "local", features: [], discovery: { on: true } } }));
    fireEvent.click(await screen.findByRole("button", { name: "Approve device" }));
    expect(await screen.findByText(/LAN discovery is on/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Close" }));
    const row = () => screen.queryByRole("link", { name: /Keys for agents/ });
    expect(row()).toBeNull();
    await act(async () => {
      release();
      await pending;
    });
    expect(row()).toBeNull();
  });

  it("does not restore the sign-in mark after the session ended during reconnect", async () => {
    const b = browser();
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.away = true;
    const services = b.open();
    await row();
    let release!: () => void;
    const gate = new Promise<void>((done) => (release = done));
    let started = false;
    b.at.routes = {
      ...routes,
      "GET /api/v1/me": async () => {
        started = true;
        await gate;
        return { body: { owner_id: "o" } };
      },
    };
    b.at.away = false;
    await waitFor(() => expect(started).toBe(true));
    await act(async () => services.unauthorized.handler());
    await screen.findByRole("heading", { name: "Sign in" });
    expect(localStorage.getItem(SIGNED_IN)).toBeNull();
    await act(async () => release());
    expect(localStorage.getItem(SIGNED_IN)).toBeNull();
  });

  it("starts over when another server answers than the one the saved copy is from", async () => {
    const b = browser();
    const at = (id: string, title: string) => ({
      ...routes,
      "GET /api/v1/me": () => ({ body: { owner_id: "o", server_id: id.repeat(64) } }),
      "GET /api/v1/library": () => libPage([libItem("t1", { title })]),
    });
    b.at.routes = at("a", "Saved plan");
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.away = true;
    b.open();
    await row();
    b.at.routes = at("b", "Of the new server");
    b.at.away = false;
    expect(await screen.findByRole("link", { name: /^Of the new server/ })).toBeTruthy();
    await waitFor(() => expect(localStorage.getItem("cadenza.server/home")).toBe(`${"a".repeat(16)} ${"b".repeat(16)}`));
  });

  it("shows nothing kept under another sign-in", async () => {
    const b = browser();
    b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.away = true;
    localStorage.setItem(SIGNED_IN, "somebody else's");
    b.open();
    await away();
    expect(screen.queryByText(/Saved plan/)).toBeNull();
  });

  it("keeps no rows of a session that ended", async () => {
    const b = browser();
    const services = b.open();
    await row();
    await waitFor(() => expect(b.kept()).toBeTruthy());
    b.at.routes = { ...routes, "GET /api/v1/library": () => refused, "GET /api/v1/me": () => refused };
    await act(() => services.library.reload());
    expect(await screen.findByRole("heading", { name: "Sign in" })).toBeTruthy();
    await waitFor(() => expect(b.kept()).toBeUndefined());
    b.at.away = true;
    b.open();
    expect(await screen.findByText("Can't open Cadenza")).toBeTruthy();
    expect(screen.queryByText(/Saved plan/)).toBeNull();
  });
});
