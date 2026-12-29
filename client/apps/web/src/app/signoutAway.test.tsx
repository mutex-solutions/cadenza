// Signing out while the server is away, in a browser that hides the session's cookie from the page.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { endOwedSession } from "./signedOut.ts";
import { libPage, makeServices, renderWith, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

const SESSION = "cadenza.session";
const OWED = "cadenza.signout-owed";
const LOGOUT = "POST /api/v1/auth/logout";

/** A server that checks each change against the session the browser holds, as the real one does; away, nothing answers. */
function world() {
  const at = { session: "ana-1", away: false, signIns: 1 };
  const up = (reply: Routes[string]): Routes[string] => {
    return (call) => {
      if (at.away) throw new TypeError("no network");
      return reply(call);
    };
  };
  const refused = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
  const signedIn = (reply: () => { body: unknown }) => up(() => (at.session ? reply() : refused));
  const routes: Routes = {
    "GET /api/v1/version": up(() => ({ body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false } })),
    "GET /api/v1/auth/methods": up(() => ({ body: { passkey: false, email_link: false, password: true } })),
    "GET /api/v1/me": signedIn(() => ({ body: { owner_id: at.session.split("-")[0], email: "", role: "member", csrf: at.session } })),
    "GET /api/v1/library": signedIn(() => libPage([])),
    [LOGOUT]: up((call) => {
      if (!at.session) return refused;
      if (call.headers["X-Cadenza-CSRF"] !== at.session)
        return { status: 403, body: { error: { kind: "forbidden", message: "this change is missing its CSRF check" } } };
      at.session = "";
      return { body: {} };
    }),
    "POST /api/v1/auth/login": up(() => {
      at.session = `ben-${++at.signIns}`;
      return { body: { token: "t", expires: 1 } };
    }),
  };
  const open = () => {
    const made = makeServices(routes);
    const page = renderWith(<App />, made.services);
    return { ...made, close: () => page.unmount() };
  };
  return { at, open, routes };
}

const go = (path: string) =>
  act(() => {
    history.pushState(null, "", path);
    dispatchEvent(new PopStateEvent("popstate"));
  });

async function signOut() {
  go("/settings/account");
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
  await waitFor(() => expect(localStorage.getItem("cadenza.signedIn")).toBeNull());
  await screen.findByRole("heading", { name: "Sign in" });
  go("/");
}

const empty = /Nothing here yet/;
const kept = (key: string) => localStorage.getItem(key);

beforeEach(() => history.replaceState(null, "", "/"));
afterEach(() => {
  vi.useRealTimers();
  document.cookie = "cadenza_csrf=; Max-Age=0";
});

describe("signing out while the server is away, where the page can't read the cookie", () => {
  it("ends the session on the next visit, and shows nothing of the account", async () => {
    const w = world();
    const first = w.open();
    await screen.findByText(empty);
    expect(kept(SESSION)).toBe("ana-1");
    w.at.away = true;
    await signOut();
    expect([kept(OWED), kept(SESSION)]).toEqual(["ana-1", null]);
    first.close();

    // Still away.
    const second = w.open();
    await screen.findByText("Can't open Cadenza");
    expect(second.f.of("GET", "/api/v1/library")).toHaveLength(0);
    second.close();

    w.at.away = false;
    const third = w.open();
    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(w.at.session).toBe("");
    expect(kept(OWED)).toBeNull();
    expect(third.f.of("GET", "/api/v1/library")).toHaveLength(0);
  });

  it("does so too when the page was opened while the server was away", async () => {
    const w = world();
    w.open().close();
    const online = w.open();
    await screen.findByText(empty);
    online.close();
    w.at.away = true;
    const offline = w.open();
    await signOut();
    expect(kept(OWED)).toBe("ana-1");
    offline.close();
    w.at.away = false;
    w.open();
    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(w.at.session).toBe("");
  });

  it("leaves whoever signed in since alone", async () => {
    localStorage.setItem(OWED, "ana-1");
    const w = world();
    w.at.session = "ben-2";
    const { f } = w.open();
    await screen.findByText(empty);
    expect(f.of("POST", "/api/v1/auth/logout").map((c) => c.headers["X-Cadenza-CSRF"])).toEqual(["ana-1"]);
    expect(w.at.session).toBe("ben-2");
    expect([kept(OWED), kept(SESSION)]).toEqual([null, "ben-2"]);
  });

  it("from a page left at sign-in, once the server answers, and then lets somebody in", async () => {
    const w = world();
    w.open();
    await screen.findByText(empty);
    w.at.away = true;
    await signOut();
    expect(screen.queryByLabelText("Password")).toBeNull();
    w.at.away = false;
    act(() => void window.dispatchEvent(new Event("online")));
    fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "pw" } });
    expect(w.at.session).toBe("");
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await screen.findByText(empty);
    expect([w.at.session, kept(SESSION)]).toEqual(["ben-2", "ben-2"]);
  });

  it("from a page that couldn't open, once the server answers", async () => {
    localStorage.setItem(OWED, "ana-1");
    const w = world();
    w.at.away = true;
    w.open();
    await screen.findByText("Can't open Cadenza");
    w.at.away = false;
    act(() => void window.dispatchEvent(new Event("online")));
    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(w.at.session).toBe("");
  });

  it("also when the page is closed before the server answered", async () => {
    const w = world();
    const page = w.open();
    await screen.findByText(empty);
    w.routes[LOGOUT] = () => new Promise(() => undefined);
    go("/settings/account");
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(kept(OWED)).toBe("ana-1");
    page.close();
  });
});

it("keeps no note of a session whose cookie the page can read", async () => {
  document.cookie = "cadenza_csrf=ana-1";
  world().open();
  await screen.findByText(empty);
  expect(kept(SESSION)).toBeNull();
});

it("keeps a sign-out that came to be owed while the server was told of an earlier one", async () => {
  localStorage.setItem(OWED, "ana-1");
  let answer: () => void = () => undefined;
  const client = { call: vi.fn(() => new Promise<void>((r) => (answer = r))) };
  const ended = endOwedSession(client as never, undefined);
  localStorage.setItem(OWED, "ben-2");
  answer();
  expect(await ended).toBe(true);
  expect(kept(OWED)).toBe("ben-2");
});
