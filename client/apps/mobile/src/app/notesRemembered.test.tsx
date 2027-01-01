// What the phone remembers of whether each server has notes, from sign-in to sign-out, and the page New note opens by it.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, render, renderHook, screen, waitFor } from "@testing-library/react-native";
import { heardFeatures } from "@cadenza/app-state";
import { CanvasPage } from "../features/canvas/CanvasPage";
import { createSourceStore, type SourceToken } from "../lib/sourceStore";
import { notePrefs } from "../native/notePrefs";
import { fakeDisk } from "../test/disk";
import { noteMocks, secureStoreModule } from "../test/noteMocks";
import { notePage } from "../test/notePage";
import { shellOf } from "../test/shellSources";
import { SafeArea } from "../test/safeArea";
import { ShellContext, type Shell } from "./shell";
import type { SourceConn } from "./connections";
import { useNotesHeard } from "./useNotesHeard";
import { useSources, type Sources } from "./useSources";

type Mocks = typeof import("../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../test/notePage")>("../test/notePage").noteWebView);
jest.mock("../features/note/notes", () => jest.requireActual<Mocks>("../test/noteMocks").notesModule);
jest.mock("../native/secureStore", () => jest.requireActual<Mocks>("../test/noteMocks").secureStoreModule);
jest.mock("../native/notifications", () => ({ ensureNotifications: async () => undefined }));
jest.mock("../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../native/photos", () => ({ pickPhotos: jest.fn() }));
jest.mock("../native/newPlace", () => ({ savePlace: jest.fn() }));

const HOME = { id: "home.example", name: "Home", url: "https://home.example", addedAt: 0 };
const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
const TOKEN: SourceToken = { kind: "password", token: "fixture" };

/** What each server says it can do, by address; one that isn't here can't be reached. */
let servers: Record<string, string[]> = {};
/** When set, a server's word on itself arrives only then. */
let held: Promise<void> | undefined;
let asked: string[] = [];

beforeEach(() => {
  noteMocks.reset();
  notePage.reset();
  [servers, held, asked] = [{}, undefined, []];
  jest.spyOn(globalThis, "fetch").mockImplementation(async (input) => {
    const { origin, pathname } = new URL(String(input));
    const features = servers[origin];
    if (!features) throw new TypeError("no network");
    if (pathname === "/api/v1/version") {
      asked.push(origin);
      await held;
      return Response.json({ mode: "public", features });
    }
    if (pathname === "/api/v1/me") return Response.json({ owner_id: "ana", server_id: `server of ${origin}` });
    return Response.json({ error: { code: "not_found", message: "no such API call" } }, { status: 404 });
  });
});
afterEach(() => {
  jest.restoreAllMocks();
});

/** The app as it starts, with what the phone has in store. open: the source New note was pressed for. */
async function start(open?: string) {
  const store = createSourceStore(secureStoreModule.secureStore);
  const disks = new Map<string, ReturnType<typeof fakeDisk>>();
  const diskOf = (id: string) => disks.get(id) ?? (disks.set(id, fakeDisk()), disks.get(id)!);
  const now: { sources?: Sources } = {};
  const { shell } = shellOf([]);
  function Phone() {
    const sources = (now.sources = useSources(store, diskOf));
    if (!sources.list) return null;
    return (
      <SafeArea>
        <ShellContext.Provider value={{ ...shell, sources } as unknown as Shell}>
          {open ? <CanvasPage source={open} /> : null}
        </ShellContext.Provider>
      </SafeArea>
    );
  }
  const view = await render(<Phone />);
  await waitFor(() => expect(now.sources?.list).toBeDefined());
  const sources = () => now.sources!;
  return {
    sources,
    signIn: (url: string) => act(async () => void (await sources().add(url, TOKEN))),
    close: () => view.unmount(),
  };
}

/** Starts the app, lets the servers that can be reached say what they are, and closes it again. */
async function startAndClose() {
  asked = [];
  const app = await start();
  await waitFor(() => expect(asked.sort()).toEqual(Object.keys(servers).sort()));
  await act(async () => undefined);
  await app.close();
}

/** A phone signed in to these by an earlier version of the app, which kept nothing about notes. */
async function signedInBefore(...list: (typeof HOME)[]) {
  const store = createSourceStore(secureStoreModule.secureStore);
  await store.saveSources(list);
  for (const { id } of list) {
    await store.signedInAs(id, "ana", false);
    await store.setToken(id, TOKEN);
  }
}

const has = (id: string) => notePrefs.hasNotes(id);

async function opensNotePage(id: string, yes: boolean) {
  const app = await start(id);
  expect(await screen.findByTestId(yes ? "note-status" : "canvas-publish")).toBeTruthy();
  expect(screen.queryByTestId(yes ? "canvas-publish" : "note-status")).toBeNull();
  await app.close();
}

it("opens the note page without a connection after a sign-in, though no note was ever opened", async () => {
  servers = { [HOME.url]: ["editing", "notes"] };
  const app = await start();
  await app.signIn(HOME.url);
  await waitFor(() => expect(asked).toEqual([HOME.url]));
  await act(async () => undefined);
  await app.close();
  servers = {};
  await opensNotePage(HOME.id, true);
});

it("keeps each server's own word: one without notes keeps the page with Publish", async () => {
  servers = { [HOME.url]: ["editing", "notes"], [WORK.url]: ["editing"] };
  await signedInBefore(HOME, WORK);
  await startAndClose();
  servers = {};
  await opensNotePage(HOME.id, true);
  await opensNotePage(WORK.id, false);
});

it("hears of a server that gains notes by an update, and of one that has them no more", async () => {
  servers = { [HOME.url]: ["editing"] };
  await signedInBefore(HOME);
  await startAndClose();
  expect(await has(HOME.id)).toBe(false);
  servers = { [HOME.url]: ["editing", "notes"] };
  await startAndClose();
  expect(await has(HOME.id)).toBe(true);
  servers = { [HOME.url]: ["editing"] };
  await startAndClose();
  expect(await has(HOME.id)).toBe(false);
});

it("after an update of the app, keeps the old page until the server could be asked once", async () => {
  await signedInBefore(HOME);
  await opensNotePage(HOME.id, false);
  servers = { [HOME.url]: ["editing", "notes"] };
  await startAndClose();
  servers = {};
  await opensNotePage(HOME.id, true);
});

it("keeps what a server said while it can't be reached, and when the sign-in only ran out", async () => {
  servers = { [HOME.url]: ["editing", "notes"] };
  await signedInBefore(HOME);
  await startAndClose();
  servers = {};
  const app = await start();
  await act(async () => undefined);
  expect(await has(HOME.id)).toBe(true);
  await act(() => app.sources().signOut(HOME.id, true));
  expect(await has(HOME.id)).toBe(true);
  await app.close();
});

it.each(["before", "after"])("forgets it with the sign-out, when the server answered %s it", async (when) => {
  servers = { [HOME.url]: ["editing", "notes"], [WORK.url]: ["editing", "notes"] };
  await signedInBefore(HOME, WORK);
  let answer = () => {};
  if (when === "after") held = new Promise<void>((go) => (answer = go));
  const app = await start();
  await waitFor(() => expect(asked).toHaveLength(2));
  await act(async () => undefined);
  expect(await has(HOME.id)).toBe(when === "before");
  // Signed out, the source is still asked what its server is.
  await act(() => app.sources().signOut(HOME.id));
  await act(async () => answer());
  await waitFor(async () => expect(await has(WORK.id)).toBe(true));
  expect(await has(HOME.id)).toBe(false);
  await app.close();
});

it("keeps no answer that comes between the sign-out and the next drawing", async () => {
  const conns = { [HOME.id]: { signedIn: true, client: {} } as unknown as SourceConn };
  const { client } = conns[HOME.id]!;
  let signIn = 1;
  const store = { signInOf: () => signIn };
  await renderHook(() => useNotesHeard(conns, store));
  heardFeatures(client, ["notes"]);
  expect(await has(HOME.id)).toBe(true);
  noteMocks.reset();
  signIn++;
  heardFeatures(client, ["notes"]);
  expect(await has(HOME.id)).toBe(false);
});
