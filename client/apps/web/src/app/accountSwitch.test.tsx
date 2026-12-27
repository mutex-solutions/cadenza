// What one person leaves in the browser must not reach the next one, and must still be there for the same person.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { RECENT_KEY, artifactOpened, parseSyncChoice, readPictures, serializeRecent, sharpChoice } from "@cadenza/app-state";
import { memoryStorage } from "@cadenza/app-transport";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { made, type FakeEditor } from "../features/artifact/note/test/fakeEditor.ts";
import { shared } from "../features/sharing/fixtures.ts";
import { App } from "./App.tsx";
import { afterFirstScreen, firstScreenShows } from "./firstScreen.ts";
import { everythingSeenPref, notesStartPref } from "./notePrefs.ts";
import { passkeyUsedPref, shareDestPref } from "./prefs.ts";
import { setSyncChoice } from "./settingsSync.ts";
import { words } from "./unsentStore.ts";
import { HOME } from "./unsentWords.ts";
import { libPage, makeServices, renderWith, thread, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

vi.mock("../features/artifact/note/loadEditor.ts", () => ({ loadEditor: () => import("../features/artifact/note/test/fakeEditor.ts") }));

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

/** Opens a new canvas; with words, types them. The server has no route to save them, so they stay in the browser. */
async function openCanvas(words?: string) {
  const before = made.length;
  go("/new");
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  if (words) {
    act(() => editor.type(words));
    window.dispatchEvent(new Event("pagehide"));
  }
  return editor;
}

const keptNotes = () =>
  words
    .all(HOME, "note")
    .map(([, text]) => text)
    .join();

describe("someone else signs in on this browser", () => {
  it("uses only the current account's role in More", async () => {
    let owner = true;
    const { at, expire } = start({
      "GET /api/v1/me": () => ({ body: owner ? { owner_id: "ana", role: "owner" } : { owner_id: "ben", role: "member" } }),
    });
    const more = async () => {
      fireEvent.click(await screen.findByRole("button", { name: "More" }));
      await screen.findByRole("menu");
    };
    await more();
    expect(await screen.findByText("Admin")).toBeTruthy();
    await expire();
    at.next = "ben";
    owner = false;
    await signIn();
    await more();
    expect(screen.queryByText("Admin")).toBeNull();
  });

  it("removes held and queued messages as soon as the session ends", async () => {
    const { services, expire } = start();
    await screen.findByText(/Nothing here yet/);
    const { toaster } = services;
    act(() => {
      toaster.show("Removed", () => undefined);
      toaster.hold(true);
      toaster.news("Waiting");
    });
    await expire();
    expect(toaster.getState()).toBeNull();
  });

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

  it("does not show them the last person's share requests, not even until their own are read", async () => {
    let ana = true;
    const { at, expire, f } = start({
      "GET /api/v1/shared": () => (ana ? { body: { items: [shared()] } } : new Promise<never>(() => undefined)),
    });
    expect(await screen.findByText(/Mai wants to share an artifact/)).toBeTruthy();
    await expire();
    ana = false;
    at.next = "ben";
    const before = f.of("GET", "/api/v1/shared").length;
    await signIn();
    await waitFor(() => expect(f.of("GET", "/api/v1/shared").length).toBeGreaterThan(before));
    expect(screen.queryByText(/Mai wants to share an artifact/)).toBeNull();
  });

  it("does not open the last person's unsaved canvas or half-written answers", async () => {
    sessionStorage.setItem("cadenza.answer.q1", JSON.stringify({ choice: null, note: "Ana's note" }));
    words.keep(HOME, "answer", "q2", JSON.stringify({ choice: null, note: "Ana's note" }));
    const { at, expire } = start();
    await screen.findByText(/Nothing here yet/);
    await openCanvas("Ana's plan");
    expect(keptNotes()).toContain("Ana's plan");
    await expire();
    at.next = "ben";
    await signIn();
    go("/");
    await screen.findByText(/Nothing here yet/);
    expect(keptNotes()).toBe("");
    expect((await openCanvas()).box.value).toBe("\n");
    expect(sessionStorage.getItem("cadenza.answer.q1")).toBeNull();
    expect(words.all(HOME, "answer")).toEqual([]);
  });

  it("shows them the line about agents reading along again, and new notes stay Only you", async () => {
    everythingSeenPref.set(true);
    notesStartPref.set("owner");
    const { at, expire } = start();
    await screen.findByText(/Nothing here yet/);
    await expire();
    at.next = "ben";
    await signIn();
    await screen.findByText(/Nothing here yet/);
    expect(everythingSeenPref.get()).toBe(false);
    expect(notesStartPref.get()).toBe("owner");
    notesStartPref.set("level");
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
  expect(keptNotes()).toContain("Ana's plan");
  expect(words.read(HOME, "answer", "q1")).toContain("Ana's note");
});

it("sends the note text a closed tab left behind once the person is signed in", async () => {
  const saved: unknown[] = [];
  const state = { newId: "d_aaaaaaaaaaaaaaaaaaaaaaaaaa", revision: 0, baseVersion: 0, base: { title: "", body: "", files: [] } };
  const kept = { text: { title: "Idea", body: "typed before the tab closed", files: [] }, state };
  words.keep(HOME, "note", "e1", JSON.stringify({ scope: "home", note: `d:${state.newId}`, kept, at: 1 }));
  start({
    "POST /api/v1/drafts": (c) => {
      saved.push(c.body);
      return { status: 201, body: { id: state.newId, revision: 1, updated_at: 1 } };
    },
    [`POST /api/v1/drafts/${state.newId}/publish`]: () => ({ status: 201, body: { artifact_id: "t9", post_id: "p1", version: 1 } }),
  });
  await waitFor(() =>
    expect(saved).toMatchObject([{ new_id: state.newId, title: "Idea", body: "typed before the tab closed", live: true }]),
  );
  await waitFor(() => expect(words.read(HOME, "note", "e1")).toBeNull());
});

it("signing out deletes note text the server never got", async () => {
  const state = { newId: "d_aaaaaaaaaaaaaaaaaaaaaaaaaa", revision: 0, baseVersion: 0, base: { title: "", body: "", files: [] } };
  const kept = { text: { title: "Idea", body: "never sent", files: [] }, state };
  words.keep(HOME, "note", "e1", JSON.stringify({ scope: "home", note: `d:${state.newId}`, kept, at: 1 }));
  const saved: unknown[] = [];
  start({
    "POST /api/v1/drafts": (c) => {
      saved.push(c.body);
      return { status: 503, body: { error: { kind: "unavailable", message: "down" } } };
    },
  });
  await screen.findByText(/Nothing here yet/);
  await waitFor(() => expect(saved.length).toBeGreaterThan(0));
  expect(keptNotes()).toContain("never sent");
  go("/settings/server");
  fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
  expect(await screen.findByText(/^Not sent yet: text in 1 canvas/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Delete and sign out" }));
  await screen.findByLabelText("Password");
  expect(keptNotes()).toBe("");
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
    vi.stubGlobal("Notification", { permission: "granted" });
    settings();
    start();
    await waitFor(() => expect(document.title).toContain("Settings"));
    fireEvent.click(await screen.findByRole("button", { name: "Sign out" }));
    await screen.findByLabelText("Password");
    await waitFor(() => expect(unsubscribe).toHaveBeenCalled());
    expect(close).toHaveBeenCalled();
    expect(document.title).toBe("Sign in · Cadenza");
  });

  // WebKit on Linux stops the whole page when it is asked for a subscription.
  it("asks for no subscription where notifications were never allowed", async () => {
    const pushManager = vi.fn();
    const getNotifications = vi.fn(async () => []);
    const reg = {
      getNotifications,
      get pushManager() {
        return pushManager();
      },
    };
    vi.stubGlobal("navigator", Object.create(navigator, { serviceWorker: { value: { getRegistration: async () => reg } } }));
    vi.stubGlobal("Notification", { permission: "default" });
    const { dropTraces } = await import("./signedOut.ts");
    await dropTraces();
    expect(getNotifications).toHaveBeenCalled();
    expect(pushManager).not.toHaveBeenCalled();
  });

  it("leaves the notifications of who signed in meanwhile", async () => {
    const unsubscribe = vi.fn(async () => true);
    const reg = { getNotifications: async () => [], pushManager: { getSubscription: async () => ({ unsubscribe }) } };
    vi.stubGlobal("navigator", Object.create(navigator, { serviceWorker: { value: { getRegistration: async () => reg } } }));
    vi.stubGlobal("Notification", { permission: "granted" });
    const { dropTraces } = await import("./signedOut.ts");
    // What drops them came late, and another tab signed in before it.
    localStorage.setItem("cadenza.signedIn", "newer");
    await dropTraces();
    expect(unsubscribe).not.toHaveBeenCalled();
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

  it("goes on saying so when what loads later has come", async () => {
    history.replaceState(null, "", "/signin/email");
    const { services } = makeServices(world("").routes);
    renderWith(<App />, services);
    const words = await screen.findByText(/This link has no sign-in code/);
    // The link is out of the address by now, and the app draws again.
    expect(location.pathname).toBe("/");
    const later = new Promise<void>((ok) => afterFirstScreen(ok));
    firstScreenShows();
    await act(() => later);
    expect(words.isConnected).toBe(true);
  });
});

describe("another tab", () => {
  // As a browser does it: what the other tab wrote is there before this one hears of it.
  const tell = (key: string, oldValue: string | null, newValue: string | null) =>
    act(async () => {
      if (newValue === null) localStorage.removeItem(key);
      else localStorage.setItem(key, newValue);
      window.dispatchEvent(new StorageEvent("storage", { key, oldValue, newValue }));
    });

  it("signing out signs this one out", async () => {
    start();
    await screen.findByText(/Nothing here yet/);
    await tell("cadenza.signedIn", "1", null);
    expect(await screen.findByLabelText("Password")).toBeTruthy();
  });

  it("signing out and in again before this one hears of it does not end the new sign-in", async () => {
    const { services } = start();
    await screen.findByText(/Nothing here yet/);
    const reset = vi.spyOn(services.sources, "resetSession");
    localStorage.setItem("cadenza.signedIn", "newer");
    // A tab the browser had stopped hears of both only when it goes on.
    await act(
      async () => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.signedIn", oldValue: "1", newValue: null })),
    );
    await act(() => new Promise((ok) => setTimeout(ok)));
    expect(localStorage.getItem("cadenza.signedIn")).toBe("newer");
    expect(reset).not.toHaveBeenCalled();
    expect(screen.queryByLabelText("Password")).toBeNull();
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
    const reload = vi.spyOn(location, "reload").mockImplementation(() => undefined);
    const banner = vi.spyOn(passkeyUsedPref, "subscribe");
    const { f } = start();
    const page = await screen.findByText(/Nothing here yet/);
    // Wait until the passkey note has used the sign-in answer. Neither it nor the closed menu asks again.
    const asked = () => f.of("GET", "/api/v1/me").length;
    await waitFor(() => expect(banner).toHaveBeenCalled());
    expect(asked()).toBe(1);
    await tell("cadenza.signedIn", null, "1");
    // What follows other tabs has its own file: it has heard of it by now.
    await act(() => import("./signedOut.ts").then(() => new Promise((ok) => setTimeout(ok))));
    expect(screen.getByText(/Nothing here yet/)).toBe(page);
    expect(asked()).toBe(1);
    expect(reload).not.toHaveBeenCalled();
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
    await screen.findByText(/Not saved/);
    const tried = f.of("POST", "/api/v1/drafts").length;
    expect(tried).toBeGreaterThan(0);
    // The other tab forgets this person's words before it names the next one, whose own words stay.
    localStorage.setItem("cadenza.unsent-mark/", "ben is here");
    localStorage.setItem("cadenza.unsent/home/draft/ben", "{}");
    await tell("cadenza.account", "ana", "ben");
    await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
    await act(() => new Promise((ok) => setTimeout(ok)));
    expect(f.of("POST", "/api/v1/drafts")).toHaveLength(tried);
    expect(localStorage.getItem("cadenza.unsent/home/draft/ben")).toBe("{}");
  });
});

describe("an answer from before a sign-in", () => {
  it("does not sign out who signed in in another tab while this one opened", async () => {
    let refuse = () => {};
    const w = world("");
    const me = w.routes["GET /api/v1/me"]!;
    let asked = 0;
    w.routes["GET /api/v1/me"] = (call) => (++asked === 1 ? new Promise((go) => (refuse = () => go(refused))) : me(call));
    renderWith(<App />, makeServices(w.routes).services);
    await waitFor(() => expect(asked).toBe(1));
    // Ben signs in in another tab, which shares the cookie and what the browser keeps.
    w.at.account = "ben";
    document.cookie = "cadenza_csrf=ben-1";
    localStorage.setItem("cadenza.signedIn", "1");
    await act(async () => refuse());
    // Taking the mark away would sign the other tab out.
    expect(localStorage.getItem("cadenza.signedIn")).toBe("1");
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  });

  // The API's cookie is of its own host: the tabs share what the browser keeps, and can't read the session.
  const twoHosts = { origin: "https://app.example.com", baseUrl: "https://api.example.com" };
  const mark = () => localStorage.getItem("cadenza.signedIn");

  it("does not sign out who signed in in another tab when the API is on another host", async () => {
    let refuse = () => {};
    const w = world("");
    const me = w.routes["GET /api/v1/me"]!;
    let asked = 0;
    w.routes["GET /api/v1/me"] = (call) => (++asked === 1 ? new Promise((go) => (refuse = () => go(refused))) : me(call));
    renderWith(<App />, makeServices(w.routes, twoHosts).services);
    await waitFor(() => expect(asked).toBe(1));
    w.at.account = "ben";
    localStorage.setItem("cadenza.account", "ben");
    localStorage.setItem("cadenza.signedIn", "1");
    await act(async () => refuse());
    expect(mark()).toBe("1");
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
  });

  it("does not sign out the same person who signed in again in another tab when the API is on another host", async () => {
    let refuse = () => {};
    const held = { "GET /api/v1/auth/devices": () => new Promise<typeof refused>((go) => (refuse = () => go(refused))) };
    const { services } = makeServices(world("ana", held).routes, twoHosts);
    renderWith(<App />, services);
    await screen.findByText(/Nothing here yet/);
    const first = mark();
    const late = services.client.call("signin-devices").catch((e: unknown) => e);
    // The other tab: a new sign-in, after the session ran out.
    const tab = makeServices(world("ana").routes, twoHosts).services;
    const other = renderWith(<App />, tab);
    await within(other.container).findByText(/Nothing here yet/);
    act(() => tab.unauthorized.handler());
    await signIn();
    await waitFor(() => expect(mark()).toBeTruthy());
    const second = mark();
    expect(second).not.toBe(first);
    other.unmount();
    refuse();
    await act(async () => void (await late));
    expect(mark()).toBe(second);
  });

  it("a page opened again keeps the mark of its sign-in, a new sign-in over it gets its own", async () => {
    localStorage.setItem("cadenza.signedIn", "first");
    localStorage.setItem("cadenza.account", "ana");
    const page = renderWith(<App />, makeServices(world("ana").routes).services);
    await screen.findByText(/Nothing here yet/);
    expect(mark()).toBe("first");
    page.unmount();
    // An emailed link signs in without a sign-out before it.
    history.replaceState(null, "", "/signin/email#token=t");
    const finish = "POST /api/v1/auth/email/finish";
    renderWith(<App />, makeServices(world("ana", { [finish]: () => ({ body: { token: "t", expires: 1 } }) }).routes).services);
    await screen.findByText(/Nothing here yet/);
    expect(mark()).toBeTruthy();
    expect(mark()).not.toBe("first");
  });

  it("does not take the page from who signs in while the last one's copy is still being emptied", async () => {
    const { at, expire, services } = start();
    await screen.findByText(/Nothing here yet/);
    await expire();
    let emptied = () => {};
    vi.spyOn(services.sync, "clear").mockImplementationOnce(() => new Promise((ok) => (emptied = ok)));
    act(() => services.unauthorized.handler());
    at.next = "ben";
    await signIn();
    expect(await screen.findByText(/Nothing here yet/)).toBeTruthy();
    await act(async () => emptied());
    expect(screen.queryByLabelText("Password")).toBeNull();
    expect(screen.getByText(/Nothing here yet/)).toBeTruthy();
  });
});
