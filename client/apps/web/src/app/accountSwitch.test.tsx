// What one person leaves in the browser must not reach the next one, and must still be there for the same person.
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { RECENT_KEY, artifactOpened, parseSyncChoice, readPictures, serializeRecent, sharpChoice } from "@cadenza/app-state";
import { memoryStorage } from "@cadenza/app-transport";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { App } from "./App.tsx";
import { shareDestPref } from "./prefs.ts";
import { setSyncChoice } from "./settingsSync.ts";
import { words } from "./unsentStore.ts";
import { HOME } from "./unsentWords.ts";
import { libPage, makeServices, renderWith, thread, type Routes } from "./test/helpers.tsx";

const refused = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };
const offline = () => {
  throw new TypeError("no network");
};

/** One server with a session: who is signed in, and what happens when they sign out or in. */
function world(account: string, extra: Routes = {}) {
  const at = { account, next: account };
  const as = (reply: () => { body: unknown }) => () => (at.account ? reply() : refused);
  const routes: Routes = {
    "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false } }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
    "GET /api/v1/me": as(() => ({ body: { owner_id: at.account, email: `${at.account}@acme.dev`, role: "member" } })),
    "GET /api/v1/threads": as(() => ({ body: { threads: [] } })),
    "GET /api/v1/library": as(() => libPage([])),
    "GET /api/v1/drafts": as(() => ({ body: { drafts: [] } })),
    "GET /api/v1/notifications": as(() => ({ body: { items: [] } })),
    "POST /api/v1/auth/logout": () => {
      at.account = "";
      return { body: {} };
    },
    "POST /api/v1/auth/login": () => {
      at.account = at.next;
      return { body: { token: "t", expires: 1 } };
    },
    ...extra,
  };
  return { at, routes };
}

const opened = (title: string) => ({
  ...artifactOpened({ source: "", origin: location.origin, where: "Home", id: "t1", title }),
  openedAt: Date.now(),
});

async function signIn() {
  fireEvent.change(await screen.findByLabelText("Password"), { target: { value: "pw" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
}

const go = (path: string) =>
  act(() => {
    history.pushState(null, "", path);
    dispatchEvent(new PopStateEvent("popstate"));
  });

beforeEach(() => history.replaceState(null, "", "/"));
afterEach(() => {
  sessionStorage.clear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  document.cookie = "cadenza_csrf=; Max-Age=0";
  forgetUnsavedDrafts();
});

/** Shows the app signed in as ana, with a session that can end by itself. */
function start(extra: Routes = {}) {
  const w = world("ana", extra);
  const storage = memoryStorage();
  const made = makeServices(w.routes, { storage });
  renderWith(<App />, made.services);
  const expire = async () => {
    w.at.account = "";
    await act(() => made.services.library.reload());
    await screen.findByLabelText("Password");
  };
  return { ...w, ...made, storage, expire };
}

async function openCanvas(title?: string) {
  go("/new");
  const field = (await screen.findByRole("textbox", { name: "Title" })) as HTMLInputElement;
  if (title) fireEvent.change(field, { target: { value: title } });
  return field;
}

describe("someone else signs in on this browser", () => {
  it("does not show them what the last person opened", async () => {
    localStorage.setItem(RECENT_KEY, serializeRecent([opened("Ana's salary review")]));
    const { at, expire, services } = start();
    expect(await screen.findByRole("button", { name: "Recently viewed, 1" })).toBeTruthy();
    await expire();
    at.next = "ben";
    await signIn();
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    expect(services.recent.getState().entries).toEqual([]);
    expect(localStorage.getItem(RECENT_KEY) ?? "").not.toContain("salary");
  });

  it("does not open the last person's unsaved canvas or half-written answers", async () => {
    sessionStorage.setItem("cadenza.answer.q1", JSON.stringify({ choice: null, note: "Ana's note" }));
    words.keep(HOME, "answer", "q2", JSON.stringify({ choice: null, note: "Ana's note" }));
    const { at, expire } = start();
    await screen.findByText(/Nothing here yet/);
    await openCanvas("Ana's plan");
    await expire();
    at.next = "ben";
    await signIn();
    go("/");
    await screen.findByText(/Nothing here yet/);
    expect((await openCanvas()).value).toBe("");
    expect(sessionStorage.getItem("cadenza.answer.q1")).toBeNull();
    expect(words.all(HOME, "answer")).toEqual([]);
  });

  it("turns settings sync off, so the last person's choices never reach their account", async () => {
    const choice = { on: true, joined: true, through: "https://ana.example", categories: ["notifications"] };
    setSyncChoice(parseSyncChoice(JSON.stringify(choice)));
    localStorage.setItem("cadenza.settings-sync.notifications.seen", JSON.stringify({ question: false }));
    shareDestPref.set("links.ana.example");
    const { at, expire } = start();
    await screen.findByText(/Nothing here yet/);
    await expire();
    at.next = "ben";
    await signIn();
    await screen.findByText(/Nothing here yet/);
    const kept = Object.keys(localStorage).map((k) => localStorage.getItem(k));
    expect(kept.join()).not.toContain("ana");
    expect(localStorage.getItem("cadenza.settings-sync.notifications.seen")).toBeNull();
    expect(shareDestPref.get()).toBe("");
  });

  it.each([
    ["", () => undefined],
    [", also when the browser's storage was cleared in between", () => localStorage.clear()],
  ])("does not make their pictures smaller because the last person wanted that%s", async (_when, meanwhile) => {
    let up = true;
    const { at, expire, services } = start({ "GET /api/v1/pictures": () => (up ? { body: { keep_sharp: false } } : offline()) });
    await screen.findByText(/Nothing here yet/);
    await readPictures(services.client);
    await expire();
    meanwhile();
    at.next = "ben";
    await signIn();
    await screen.findByText(/Nothing here yet/);
    up = false;
    expect(await sharpChoice(services.client)()).toBe(true);
  });

  it("drops the offline copy even when the last person never signed out", async () => {
    localStorage.setItem("cadenza.source-account", "ana"); // a browser last used before accounts were noted
    localStorage.setItem(RECENT_KEY, serializeRecent([opened("Ana's salary review")]));
    const storage = memoryStorage({
      "sync:v1": { v: 1, inbox: [thread("ana-only")], threads: {}, order: [], cursor: 1 },
    });
    const { services } = makeServices(world("ben").routes, { storage });
    const seen: string[] = [];
    services.sync.subscribe((s) => seen.push(...s.inbox.map((t) => t.id)));
    renderWith(<App />, services);
    await screen.findByText(/Nothing here yet/);
    await waitFor(() => expect(services.sync.getState().ready).toBe(true));
    expect(seen).toEqual([]);
    expect(services.recent.getState().entries).toEqual([]);
  });
});

it("keeps what the same person opened and had not sent", async () => {
  localStorage.setItem(RECENT_KEY, serializeRecent([opened("Ana's salary review")]));
  words.keep(HOME, "answer", "q1", JSON.stringify({ choice: null, note: "Ana's note" }));
  const { expire } = start();
  await screen.findByRole("button", { name: "Recently viewed, 1" });
  await openCanvas("Ana's plan");
  await expire();
  await signIn();
  go("/");
  expect(await screen.findByRole("button", { name: "Recently viewed, 1" })).toBeTruthy();
  expect((await openCanvas()).value).toBe("Ana's plan");
  expect(words.read(HOME, "answer", "q1")).toContain("Ana's note");
});

describe("canvas text that could not be saved", () => {
  const down = { status: 503, body: { error: { kind: "unavailable", message: "down" } } };
  const kept = () => words.all(HOME, "draft").map(([, text]) => text);

  /** Types into a new canvas on a server that can't save it, and leaves the editor. */
  async function typed() {
    const state = { down: true };
    const saves: unknown[] = [];
    const s = start({
      "POST /api/v1/drafts": (c) => {
        if (state.down) return down;
        saves.push(c.body);
        return { body: { id: "d_1", updated_at: 1, revision: 1 } };
      },
    });
    await screen.findByText(/Nothing here yet/);
    await openCanvas("Ana's plan");
    go("/");
    await waitFor(() => expect(kept()).toHaveLength(1));
    return { ...s, state, saves };
  }

  it("is saved in the background when the app opens again, and says so", async () => {
    const { state, saves, services, routes } = await typed();
    services.toaster.dismiss();
    cleanup();
    state.down = false;
    const again = makeServices(routes);
    renderWith(<App />, again.services);
    await waitFor(() => expect(saves).toMatchObject([{ title: "Ana's plan" }]));
    await waitFor(() => expect(again.services.toaster.getState()?.text).toBe("“Ana's plan” is saved now."));
    expect(kept()).toEqual([]);
    again.services.toaster.dismiss();
  });

  it("and answers not sent are gone once the person signs out, also from an editor still open", async () => {
    const { saves, services, state } = await typed();
    words.keep(HOME, "answer", "q1", JSON.stringify({ note: "Ana's note" }));
    await openCanvas("Ana's other plan");
    go("/settings/server");
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    expect(await screen.findByText(/^Not sent yet: 1 answer and text in \d canvas/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" }));
    await screen.findByLabelText("Password");
    state.down = false;
    await act(async () => undefined);
    expect(kept()).toEqual([]);
    expect(words.all(HOME, "answer")).toEqual([]);
    await signIn();
    await screen.findByText("Settings", { selector: "h1" }).catch(() => undefined);
    expect((await openCanvas()).value).toBe("");
    expect(saves).toEqual([]);
    services.toaster.dismiss();
  });
});

it("forgets a deleted account at once", async () => {
  localStorage.setItem(RECENT_KEY, serializeRecent([opened("Ana's salary review")]));
  history.replaceState(null, "", "/settings/server");
  start({ "POST /api/v1/account/delete": () => ({ body: {} }) });
  fireEvent.click(await screen.findByRole("button", { name: "Delete account" }));
  fireEvent.change(await screen.findByLabelText(/^Type ana@acme.dev/), { target: { value: "ana@acme.dev" } });
  const buttons = screen.getAllByRole("button", { name: "Delete account" });
  fireEvent.click(buttons[buttons.length - 1]!);
  await screen.findByLabelText("Password");
  await waitFor(() => expect(localStorage.getItem("cadenza.account")).toBeNull());
  expect(localStorage.getItem(RECENT_KEY)).toBe("[]");
});

describe("signing out", () => {
  const settings = () => history.replaceState(null, "", "/settings/server");

  it("takes this browser's notifications down and clears the tab's title", async () => {
    const close = vi.fn();
    const unsubscribe = vi.fn(async () => true);
    const reg = { getNotifications: async () => [{ close }], pushManager: { getSubscription: async () => ({ unsubscribe }) } };
    vi.stubGlobal("navigator", Object.create(navigator, { serviceWorker: { value: { getRegistration: async () => reg } } }));
    settings();
    start();
    await waitFor(() => expect(document.title).toContain("Settings"));
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await screen.findByLabelText("Password");
    await waitFor(() => expect(unsubscribe).toHaveBeenCalled());
    expect(close).toHaveBeenCalled();
    expect(document.title).toBe("Cadenza");
  });

  it.each([
    ["", false],
    [" without a connection", true],
  ])("forgets answers that weren't sent%s", async (_name, away) => {
    settings();
    start(away ? { "POST /api/v1/auth/logout": offline } : {});
    const out = await screen.findByRole("button", { name: "Sign out" });
    const kept = () => Object.keys(localStorage).filter((k) => k.startsWith("cadenza.unsent/"));
    for (const key of ["q_1", "p_1.comment", "t_1.send"])
      localStorage.setItem(`cadenza.unsent/home/answer/${key}`, JSON.stringify({ text: "Ana's" }));
    // They go too, so they count.
    localStorage.setItem("cadenza.unsent/work.example/answer/q_2", JSON.stringify({ choice: "Red", queued: "1" }));
    fireEvent.click(out);
    expect(screen.getByText("Not sent yet: 2 answers and 1 comment. Signing out deletes them from this browser.")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Stay signed in" }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(kept()).toHaveLength(4);
    fireEvent.click(out);
    fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" }));
    await screen.findByLabelText("Password");
    expect(kept()).toEqual([]);
  });

  it("without a connection, ends the session on the next visit instead of opening the account again", async () => {
    document.cookie = "cadenza_csrf=ana-session";
    settings();
    let online = false;
    const w = world("ana");
    const logout = w.routes["POST /api/v1/auth/logout"]!;
    w.routes["POST /api/v1/auth/logout"] = (c) => (online ? logout(c) : offline());
    const first = renderWith(<App />, makeServices(w.routes).services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await screen.findByLabelText("Password");
    first.unmount();
    online = true;
    renderWith(<App />, makeServices(w.routes).services);
    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(w.at.account).toBe("");
  });

  it("while the server fails, ends the session on the next visit too", async () => {
    document.cookie = "cadenza_csrf=ana-session";
    settings();
    let failing = true;
    const w = world("ana");
    const logout = w.routes["POST /api/v1/auth/logout"]!;
    const failed = { status: 503, body: { error: { kind: "unavailable", message: "busy" } } };
    w.routes["POST /api/v1/auth/logout"] = (c) => (failing ? failed : logout(c));
    const first = renderWith(<App />, makeServices(w.routes).services);
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await screen.findByLabelText("Password");
    first.unmount();
    failing = false;
    renderWith(<App />, makeServices(w.routes).services);
    expect(await screen.findByLabelText("Password")).toBeTruthy();
    expect(w.at.account).toBe("");
  });

  it("without a connection, leaves a session started since alone", async () => {
    document.cookie = "cadenza_csrf=ana-session";
    localStorage.setItem("cadenza.signout-owed", "older-session");
    const { f } = start();
    await screen.findByText(/Nothing here yet/);
    expect(f.of("POST", "/api/v1/auth/logout")).toHaveLength(0);
    expect(localStorage.getItem("cadenza.signout-owed")).toBeNull();
  });
});

it("tells the other sources of missed sign-outs when the browser is back online", async () => {
  const { services } = start();
  await screen.findByText(/Nothing here yet/);
  const retry = vi.spyOn(services.sources, "retrySignOuts");
  act(() => void window.dispatchEvent(new Event("online")));
  expect(retry).toHaveBeenCalledTimes(1);
});

describe("an emailed link while someone is signed in", () => {
  const finish = "POST /api/v1/auth/email/finish";
  beforeEach(() => history.replaceState(null, "", "/signin/email#token=tok1"));

  it("signs its own person in, and keeps nothing of the one before", async () => {
    localStorage.setItem("cadenza.account", "ana");
    localStorage.setItem(RECENT_KEY, serializeRecent([opened("Ana's salary review")]));
    const w = world("ana");
    w.routes[finish] = () => {
      w.at.account = "ben";
      return { body: { token: "t", expires: 1 } };
    };
    const { services, f } = makeServices(w.routes);
    renderWith(<App />, services);
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/email/finish").map((c) => c.body)).toEqual([{ token: "tok1" }]);
    expect(localStorage.getItem("cadenza.account")).toBe("ben");
    expect(localStorage.getItem(RECENT_KEY) ?? "").not.toContain("salary");
    expect(location.hash).toBe("");
  });

  it("says so when the link no longer works, and leaves that person signed in", async () => {
    const { at } = start({
      [finish]: () => ({ status: 401, body: { error: { kind: "unauthorized", message: "This link no longer works" } } }),
    });
    expect(await screen.findByText(/This link no longer works/)).toBeTruthy();
    expect(at.account).toBe("ana");
    expect(localStorage.getItem("cadenza.signout-owed")).toBeNull();
  });
});

describe("another tab", () => {
  const tell = (key: string, oldValue: string | null, newValue: string | null) =>
    act(async () => void window.dispatchEvent(new StorageEvent("storage", { key, oldValue, newValue })));

  it("signing out signs this one out", async () => {
    start();
    await screen.findByText(/Nothing here yet/);
    await tell("cadenza.signedIn", "1", null);
    expect(await screen.findByLabelText("Password")).toBeTruthy();
  });

  it("signing in signs in this one, when it waits at sign-in", async () => {
    const { at } = start();
    await screen.findByText(/Nothing here yet/);
    await tell("cadenza.signedIn", "1", null);
    await screen.findByLabelText("Password");
    at.account = "ana";
    await tell("cadenza.signedIn", null, "1");
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    expect(screen.queryByLabelText("Password")).toBeNull();
  });

  it("signing in leaves this one's page alone when it is signed in already", async () => {
    const { f } = start();
    await screen.findByText(/Nothing here yet/);
    const asked = f.of("GET", "/api/v1/me").length;
    await tell("cadenza.signedIn", null, "1");
    expect(f.of("GET", "/api/v1/me")).toHaveLength(asked);
  });

  it("letting someone else in starts this one over, without the offline copy or half-written answers", async () => {
    const reload = vi.spyOn(location, "reload").mockImplementation(() => undefined);
    const { storage } = start();
    await screen.findByText(/Nothing here yet/);
    sessionStorage.setItem("cadenza.answer.q1", "x");
    // The tab that let Ben in has forgotten Ana's words; these are Ben's.
    words.keep(HOME, "answer", "q2", "Ben's");
    await waitFor(() => expect(storage.dump()["sync:v1"]).toBeDefined());
    await tell("cadenza.account", "ana", "ben");
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    expect(storage.dump()["sync:v1"]).toBeUndefined();
    expect(sessionStorage.getItem("cadenza.answer.q1")).toBeNull();
    expect(words.read(HOME, "answer", "q2")).toBe("Ben's");
  });

  it("letting someone else in saves nothing of an open canvas into their account", async () => {
    // The page goes with the reload, and an editor saves then.
    const reload = vi.spyOn(location, "reload").mockImplementation(() => void window.dispatchEvent(new Event("pagehide")));
    const { f } = start({ "POST /api/v1/drafts": offline });
    await screen.findByText(/Nothing here yet/);
    await openCanvas("Ana's plan");
    act(() => void window.dispatchEvent(new Event("pagehide")));
    await waitFor(() => expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1));
    await screen.findByText(/Not saved/);
    // The other tab forgets this person's words before it names the next one, whose own words stay.
    localStorage.setItem("cadenza.unsent-mark/", "ben is here");
    localStorage.setItem("cadenza.unsent/home/draft/ben", "{}");
    await tell("cadenza.account", "ana", "ben");
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    await act(() => new Promise((ok) => setTimeout(ok)));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(1);
    expect(localStorage.getItem("cadenza.unsent/home/draft/ben")).toBe("{}");
  });
});
