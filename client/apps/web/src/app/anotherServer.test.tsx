// A server set up anew at the same address: its first account has the same id as the one before, and nothing kept for that
// one reaches it. What was not sent stays in that one's place, and is there again once it is back.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { RECENT_KEY } from "@cadenza/app-state";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { forgetUnsavedDrafts } from "../features/artifact/editor/unsavedDrafts.ts";
import { App } from "./App.tsx";
import { cameIn } from "./kept.ts";
import { noteLeft } from "./keptNotes.ts";
import { foldedPref, welcomePref } from "./prefs.ts";
import { putSearch, searchHere } from "./searchAddress.ts";
import { onWrites } from "./test/storageRoom.ts";
import { libPage, makeServices, renderWith } from "./test/helpers.tsx";
import { words } from "./unsentStore.ts";
import { HOME, noteServer, servers } from "./unsentWords.ts";
import "./test/screens.ts";

const NOTE = "d_aaaaaaaaaaaaaaaaaaaaaaaaaa";
const refused = { status: 401, body: { error: { kind: "unauthorized", message: "no credentials" } } };

/** What answers at the address: the server's own id, who is signed in there, and what it was sent. */
function world(server?: string) {
  const at = { server, account: "o_owner", next: "o_owner", mode: "local", email: "", sent: [] as unknown[] };
  const as = (reply: () => { status?: number; body: unknown }) => () => (at.account ? reply() : refused);
  const signsIn = () => {
    at.account = at.next;
    return { body: { token: "t", expires: 1 } };
  };
  const routes = {
    "GET /api/v1/version": () => ({
      body: { server_id: at.server, server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false },
    }),
    "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
    "GET /api/v1/me": as(() => ({ body: { owner_id: at.account, role: "owner", server_id: at.server, mode: at.mode, email: at.email } })),
    "GET /api/v1/threads": as(() => ({ body: { threads: [] } })),
    "GET /api/v1/library": as(() => libPage([])),
    "GET /api/v1/drafts": as(() => ({ body: { drafts: [] } })),
    "GET /api/v1/notifications": as(() => ({ body: { items: [] } })),
    "POST /api/v1/auth/login": signsIn,
    "POST /api/v1/auth/email/finish": signsIn,
    "POST /api/v1/drafts": (c: { body?: unknown }) => {
      at.sent.push(c.body);
      return { status: 503, body: { error: { kind: "unavailable", message: "down" } } };
    },
  };
  return { at, routes };
}

function start(server?: string) {
  const w = world(server);
  const made = makeServices(w.routes);
  const said: string[] = [];
  made.services.toaster.subscribe(() => said.push(made.services.toaster.getState()?.text ?? ""));
  const listeners = new Set<Parameters<typeof made.services.sync.subscribe>[0]>();
  const { sync } = made.services;
  made.services.sync = {
    ...sync,
    subscribe: (f) => {
      listeners.add(f);
      const stop = sync.subscribe(f);
      return () => {
        listeners.delete(f);
        stop();
      };
    },
  };
  const reconnect = () => {
    for (const connection of ["offline", "live"] as const) for (const f of listeners) f({ ...sync.getState(), connection });
  };
  renderWith(<App />, made.services);
  /** The sign-in is over; the next one is at the server with this id. */
  const signIn = async (id: string | undefined, then: () => Promise<unknown> = inside) => {
    w.at.account = "";
    await act(() => made.services.library.reload());
    const password = await screen.findByLabelText("Password");
    Object.assign(w.at, { server: id, sent: [] });
    fireEvent.change(password, { target: { value: "pw" } });
    fireEvent.click(screen.getByRole("button", { name: "Sign in with the password" }));
    await then();
  };
  return { ...w, ...made, said, signIn, reconnect };
}
const inside = () => screen.findByText(/Nothing here yet/);

const SAID = "Another server is at this address now. Unsent notes for the old one stay in this browser.";
const NAMED = "cadenza.server/home";
const [A, B] = ["a".repeat(64), "b".repeat(64)];
const known = (...ids: string[]) => ids.map((id) => id.slice(0, 16)).join(" ");

const state = { newId: NOTE, revision: 0, baseVersion: 0, base: { title: "", body: "", files: [] } };
const text = JSON.stringify({
  scope: "home",
  note: `d:${NOTE}`,
  kept: { text: { title: "Plan", body: "for the first server", files: [] }, state },
  at: 1,
});
const keepNote = () => words.keep(HOME, "note", "e1", text);
/** What runs behind the screens has started, and had its turn. */
const settled = () =>
  act(async () => {
    await import("./background.ts");
    await import("../features/artifact/note/noteSending.ts");
  });
/** The browser's notifications of this account. */
function notifications() {
  const close = vi.fn();
  const unsubscribe = vi.fn(async () => true);
  const reg = { getNotifications: async () => [{ close }], pushManager: { getSubscription: async () => ({ unsubscribe }) } };
  vi.stubGlobal("navigator", Object.create(navigator, { serviceWorker: { value: { getRegistration: async () => reg } } }));
  vi.stubGlobal("Notification", { permission: "granted" });
  return { close, unsubscribe };
}

beforeEach(() => {
  localStorage.setItem("cadenza.account", "o_owner");
  history.replaceState(null, "", "/");
});
afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  // The next test is another page.
  servers.clear();
  forgetUnsavedDrafts();
  localStorage.clear();
  sessionStorage.clear();
});

it("keeps the old server warning readable after Welcome closes", async () => {
  welcomePref.set("new");
  noteServer(HOME, A);
  localStorage.setItem("cadenza.account-person", JSON.stringify(["o_owner", known(A, A), "local", ""]));
  keepNote();
  const { routes } = world(B);
  const { services } = makeServices({
    ...routes,
    "GET /api/v1/version": () => ({ body: { ...routes["GET /api/v1/version"]().body, mode: "local", web_sources: true } }),
  });
  vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
  try {
    renderWith(<App />, services);
    await act(async () => {
      await import("./forgetAccount.ts");
      await import("../features/sources/WelcomeDialog.tsx");
    });
    expect(screen.getByRole("dialog", { name: "Welcome to Cadenza" })).toBeTruthy();
    expect(screen.getByText(SAID)).toBeTruthy();
    act(() => vi.advanceTimersByTime(16000));
    fireEvent.click(screen.getByRole("button", { name: "Not now" }));
    act(() => vi.advanceTimersByTime(14000));
    expect(screen.getByText(SAID)).toBeTruthy();
    act(() => vi.advanceTimersByTime(1000));
    expect(screen.queryByText(SAID)).toBeNull();
  } finally {
    vi.useRealTimers();
  }
});

it.each([
  { server: B, recorded: false, saves: false },
  { server: B, recorded: true, saves: false },
  { server: A, recorded: false, saves: true },
  { server: undefined, recorded: false, saves: true },
])("a kept canvas draft follows its server ($server, recorded by another tab: $recorded)", async ({ server, recorded, saves }) => {
  const { at, routes } = world(server);
  const { services } = makeServices(routes);
  cameIn.set(services.client, at.account);
  noteServer(HOME, A);
  const content = { title: "Plan", body: "for the first server", files: [] };
  const draft = JSON.stringify({ v: 1, key: "new", at: 1, content, hold: { newId: NOTE } });
  expect(words.keep(HOME, "draft", "s1", draft)).toBe(true);
  if (recorded) localStorage.setItem(NAMED, known(A, B));
  const { saveUnsavedDrafts } = await import("../features/artifact/editor/saveUnsavedDrafts.ts");
  const stop = saveUnsavedDrafts(services);
  await act(async () => {});
  stop();
  expect(at.sent).toMatchObject(saves ? [{ new_id: NOTE, body: content.body }] : []);
});

it("sends the new server nothing written for the one before, says so, and that one has it when it is back", async () => {
  const { at, said, signIn } = start(A);
  await inside();
  expect(localStorage.getItem(NAMED)).toBe(known(A, A));
  keepNote();
  const stored = localStorage.getItem("cadenza.unsent/home/note/e1");
  localStorage.setItem(RECENT_KEY, "[]");
  foldedPref.set("somewhere");

  await signIn(B);
  await settled();
  expect(at.sent).toEqual([]);
  expect(words.all(HOME, "note")).toEqual([]);
  expect(said).toContain(SAID);
  expect(localStorage.getItem(NAMED)).toBe(known(A, B));
  expect(foldedPref.get()).toBe("");
  // Neither moved nor copied.
  expect(localStorage.getItem("cadenza.unsent/home/note/e1")).toBe(stored);
  expect(Object.values(localStorage).filter((v: string) => v.includes("for the first server"))).toHaveLength(1);

  await signIn(A);
  expect(words.read(HOME, "note", "e1")).toBe(text);
  await waitFor(() => expect(at.sent).toMatchObject([{ new_id: NOTE, body: "for the first server" }]));
});

it("gives somebody else at the new server nothing of the person before, though both accounts have the same name", async () => {
  const { at, said, signIn } = start(A);
  await inside();
  Object.assign(at, { mode: "public", email: "ana@example.com" });
  await signIn(A);
  keepNote();
  words.keep("work.example", "answer", "q_1", JSON.stringify({ note: "Monday" }));
  at.email = "ben@example.com";
  await signIn(B);
  await settled();
  expect(words.sources()).toEqual([]);
  expect(Object.values(localStorage).join()).not.toMatch(/for the first server|Monday|ana@example/);
  expect(said).not.toContain(SAID);
  expect(at.sent).toEqual([]);
});

it.each([
  ["says its id for the first time", undefined, A],
  ["is the same", A, A],
  ["is too old to say one", undefined, undefined],
  ["went back to a version that says none", A, undefined],
])("keeps everything where it is when the server %s", async (_, before, now) => {
  const { said, signIn, at } = start(before);
  await inside();
  keepNote();
  foldedPref.set("somewhere");
  await signIn(now);
  await waitFor(() => expect(at.sent).toHaveLength(1));
  expect(words.read(HOME, "note", "e1")).toBe(text);
  expect(said).not.toContain(SAID);
  expect(foldedPref.get()).toBe("somewhere");
  expect(localStorage.getItem(NAMED)).toBe(now || before ? known(A, A) : null);
});

it("says nothing when nothing waits", async () => {
  const { said, signIn } = start(A);
  await inside();
  await signIn(B);
  await settled();
  expect(said).not.toContain(SAID);
});

it("keeps words of another person on the same server from the next one, as before", async () => {
  const { at, said, signIn } = start(A);
  await inside();
  keepNote();
  at.next = "o_2";
  await signIn(A);
  expect(words.all(HOME, "note")).toEqual([]);
  expect(Object.values(localStorage).join()).not.toContain("for the first server");
  expect(said).not.toContain(SAID);
});

it("another tab starts over: one that knows server ids, and one of the version before by the account alone", async () => {
  const reload = vi.spyOn(location, "reload").mockImplementation(() => undefined);
  const { signIn } = start(A);
  await inside();
  await signIn(A);
  /** What other tabs hear of: every change of a kept value, in its order. */
  const heard: [string, string | null, string | null][] = [];
  onWrites((key, value, was) => was !== value && heard.push([key, was, value]));
  await signIn(B);
  // The one before starts over when the account's name had a value and it changed.
  expect(heard.filter(([k, old]) => k === "cadenza.account" && old)).toEqual([["cadenza.account", "o_owner", null]]);
  expect(localStorage.getItem("cadenza.account")).toBe("o_owner");
  expect(heard).toContainEqual([NAMED, known(A, A), known(A, B)]);
  const tell = (key: string, oldValue: string | null, newValue: string) =>
    act(async () => void window.dispatchEvent(new StorageEvent("storage", { key, oldValue, newValue })));
  await tell(NAMED, null, known(A, A));
  await settled();
  expect(reload).not.toHaveBeenCalled();
  await tell(NAMED, known(A, A), known(A, B));
  await waitFor(() => expect(reload).toHaveBeenCalledTimes(1));
});

it("a page that another tab went ahead of forgets nothing of the new server", async () => {
  const { signIn } = start(A);
  await inside();
  await signIn(B, async () => {
    // The other tab was first.
    localStorage.setItem(NAMED, known(A, B));
    foldedPref.set("chosen at the new server");
    await inside();
  });
  expect(foldedPref.get()).toBe("chosen at the new server");
  expect(words.nameOf(HOME, "note", "e1")).toContain("bbbb");
});

it("a server that is set up anew under an open sign-in gets no notifications of the one before", async () => {
  const { close, unsubscribe } = notifications();
  Object.assign(localStorage, { "cadenza.signedIn": "first", [NAMED]: known(A, A) });
  noteServer(HOME, A);
  const { at } = start(B);
  await inside();
  await waitFor(() => expect(unsubscribe).toHaveBeenCalledTimes(1));
  expect(close).toHaveBeenCalledTimes(1);
  expect(at.sent).toEqual([]);
});

it("an emailed link that signs somebody else in leaves nothing of what the one before searched for", async () => {
  localStorage.setItem("cadenza.signedIn", "first");
  putSearch("salary");
  history.pushState(null, "", "/signin/email#token=tok1");
  const { at } = start(A);
  at.next = "o_2";
  await inside();
  const back = new Promise((ok) => window.addEventListener("popstate", ok, { once: true }));
  await act(async () => {
    history.back();
    await back;
  });
  expect(searchHere() ?? "").toBe("");
});

it.each([false, true])("a page still open sends nothing to a replacement server (another tab recorded it: %s)", async (recorded) => {
  const started = vi.spyOn(await import("./background.ts"), "startBackground");
  const { at, reconnect } = start(A);
  await inside();
  await waitFor(() => expect(started).toHaveBeenCalled());
  started.mockClear();
  keepNote();
  at.server = B;
  if (recorded) localStorage.setItem(NAMED, known(A, B));
  const online = () =>
    act(async () => {
      window.dispatchEvent(new Event("online"));
      await vi.dynamicImportSettled();
    });
  await online();
  expect(at.sent).toEqual([]);
  await waitFor(() => expect(words.all(HOME, "note")).toEqual([]));
  expect(words.read("home|", "note", "e1")).toBe(text);
  await waitFor(() => expect(started).toHaveBeenCalled());
  started.mockClear();
  expect(at.sent).toEqual([]);
  at.server = A;
  await act(async () => reconnect());
  await waitFor(() => expect(started).toHaveBeenCalled());
  expect(words.read(HOME, "note", "e1")).toBe(text);
  await online();
  expect(at.sent).toContainEqual(expect.objectContaining({ body: "for the first server" }));
});

it("an open page sends nothing as another person on the same server", async () => {
  const started = vi.spyOn(await import("./background.ts"), "startBackground");
  const { at } = start(A);
  await inside();
  await waitFor(() => expect(started).toHaveBeenCalled());
  keepNote();
  at.account = "o_2";
  await act(async () => {
    noteLeft();
    await vi.dynamicImportSettled();
  });
  expect(at.sent).toEqual([]);
});
