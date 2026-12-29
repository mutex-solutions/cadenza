// Deleting a new note on its page, and the Undo that is offered then, with the page gone as in the app.
import { noteServer, type Call } from "@cadenza/app-state/test/notes";
import { ToastView } from "@cadenza/ui-web";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { onNoteLeft } from "../../../app/keptNotes.ts";
import { notesStartPref } from "../../../app/notePrefs.ts";
import { usePath } from "../../../app/router.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import { inNote } from "../drawing/keptInNote.ts";
import NotePage from "./NotePage.tsx";
import { sendAllUnsentNotes } from "./noteSending.ts";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

let server: ReturnType<typeof noteServer>;
let full = false;
/** What the next save of a note waits for before it reaches the server. */
let wait: Promise<void> | undefined;
const others = ({ method, path }: Call) => {
  if (full && method === "POST" && path === "/api/v1/drafts")
    return { status: 403, body: { error: { kind: "forbidden", message: "You have no room for another note." } } };
  return path === "/api/v1/access" ? { body: { level: 2, new_readers: 0 } } : undefined;
};

const Page = () => (usePath().startsWith("/new") ? <NotePage /> : <p>Library</p>);

async function open() {
  const fetch: typeof globalThis.fetch = async (input, init) => {
    const [url, method] = input instanceof Request ? [input.url, input.method] : [String(input), init?.method];
    if (method === "POST" && url.endsWith("/api/v1/drafts")) await wait;
    return server.fetch(input, init);
  };
  const { services } = makeServices({}, { fetch });
  services.upload = (files) => Promise.resolve(files.map((f) => ({ sha256: "sha1", size: f.size, type: f.type, name: f.name })));
  services.resolveFile = (sha) => Promise.resolve(`blob:${sha}`);
  const before = made.length;
  renderWith(
    <>
      <Page />
      <ToastView toaster={services.toaster} />
    </>,
    services,
  );
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { editor, services };
}

const type = (editor: FakeEditor, text: string) => act(() => editor.type(text));
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
const press = (name: string) => fireEvent.click(screen.getByText(name, { selector: "button" }));
/** The page has buttons of its own called Undo: this is the message's. */
const undo = () => fireEvent.click(document.querySelector(".toast button")!);
const deleted = async (title = "Plan") => {
  press("Delete");
  await screen.findByText(`Deleted “${title}”`);
  expect(screen.getByText("Library")).toBeTruthy();
};
const stored = () => [...server.drafts.values()].map((d) => `${d.title}\n${d.body}`);

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  localStorage.clear();
  forgetWords();
  full = false;
  wait = undefined;
  server = noteServer(others);
  history.replaceState(null, "", "/new");
});
afterEach(() => {
  cleanup();
  vi.useRealTimers();
  notesStartPref.set("owner");
});

it("a deleted note comes back once with its picture and what was typed right before, for only you", async () => {
  notesStartPref.set("level");
  const { editor } = await open();
  await type(editor, "Plan\nfirst");
  await pause();
  const map = new File(["x"], "map.png", { type: "image/png" });
  fireEvent.paste(editor.box, { clipboardData: { files: [map], getData: () => "" } });
  await waitFor(() => expect(editor.box.value).toContain("map.png"));
  await type(editor, `${editor.box.value}\nlast letters`);
  const text = editor.box.value;
  await deleted();
  expect(server.drafts.size).toBe(0);
  expect(hasUnsentNotes()).toBe(false);
  undo();
  await screen.findByText("“Plan” is back, for only you");
  expect(stored()).toEqual([text]);
  expect([...server.drafts.values()][0]?.files.map((f) => f.name)).toEqual(["map.png"]);
  expect(server.saves().at(-1)?.only_you).toBe(true);
  expect(hasUnsentNotes()).toBe(false);
});

it("Delete waits for a save on its way, and Undo has the letters typed after it", async () => {
  const { editor } = await open();
  await type(editor, "Plan\none");
  let arrive = () => undefined as void;
  wait = new Promise<void>((done) => (arrive = done));
  await pause();
  await type(editor, "Plan\none two");
  press("Delete");
  await type(editor, "Plan\none two three");
  expect(server.saves()).toEqual([]);
  expect(screen.queryByText("Library")).toBeNull();
  arrive();
  await screen.findByText("Deleted “Plan”");
  expect(server.drafts.size).toBe(0);
  await pause();
  expect(server.drafts.size).toBe(0);
  undo();
  await screen.findByText("“Plan” is back, for only you");
  expect(stored()).toEqual(["Plan\none two three"]);
});

it("without a connection Undo keeps the note in this browser, and it is sent once later", async () => {
  const { editor, services } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  await deleted();
  server.state.down = true;
  const left = vi.fn();
  const off = onNoteLeft(left);
  undo();
  await screen.findByText("“Plan” is back. Saved in this browser.");
  off();
  expect(left).toHaveBeenCalledTimes(1);
  expect(hasUnsentNotes()).toBe(true);
  server.state.down = false;
  await sendAllUnsentNotes(services.client, services.sources);
  expect(stored()).toEqual(["Plan\nwords"]);
  expect(hasUnsentNotes()).toBe(false);
});

it("a note the server never had is deleted and comes back without a connection", async () => {
  const { editor } = await open();
  server.state.down = true;
  await type(editor, "Plan\nwords");
  await deleted();
  undo();
  await screen.findByText("“Plan” is back. Saved in this browser.");
  expect(JSON.stringify(words.all("home", "note"))).toContain("words");
});

it("a note that can't be deleted stays, and what was typed last is still saved", async () => {
  const { editor } = await open();
  await type(editor, "Plan\none");
  await pause();
  await type(editor, "Plan\none two");
  server.state.down = true;
  press("Delete");
  await screen.findByRole("alert");
  expect(screen.queryByText("Library")).toBeNull();
  server.state.down = false;
  await act(() => vi.advanceTimersByTimeAsync(10_000));
  expect(stored()).toEqual(["Plan\none two"]);
});

it("a lost answer to Undo makes no second note", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  await deleted();
  server.state.loseAnswer = true;
  undo();
  await screen.findByText("“Plan” is back. Saved in this browser.");
  const { services } = makeServices({}, { fetch: server.fetch });
  await sendAllUnsentNotes(services.client, services.sources);
  expect(stored()).toEqual(["Plan\nwords"]);
});

it("an Undo the server refuses says why, keeps the words and can be tried again", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  await deleted();
  full = true;
  undo();
  await screen.findByText(/no room for another note/);
  expect(hasUnsentNotes()).toBe(true);
  full = false;
  undo();
  await screen.findByText("“Plan” is back, for only you");
  expect(stored()).toEqual(["Plan\nwords"]);
});

it("without room in the browser Undo gives the words to the server", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  await deleted();
  const keep = vi.spyOn(words, "keep").mockReturnValue(false);
  undo();
  await screen.findByText("“Plan” is back, for only you");
  keep.mockRestore();
  expect(stored()).toEqual(["Plan\nwords"]);
});

it("after signing out Undo brings nothing back", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  await deleted();
  forgetWords();
  undo();
  await screen.findByText("You signed out of this source, so the text can't come back.");
  expect(server.drafts.size).toBe(0);
  expect(hasUnsentNotes()).toBe(false);
});

it("a drawing that waits for the note waits for the one that came back", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  const old = [...server.drafts.keys()][0]!;
  words.keep("home", "drawing", inNote(old), "the drawing");
  await deleted();
  undo();
  await screen.findByText("“Plan” is back, for only you");
  const now = [...server.drafts.keys()][0]!;
  expect(now).not.toBe(old);
  expect(words.all("home", "drawing")).toEqual([[inNote(now), "the drawing"]]);
});

it("a second press on Delete while the first one waits changes nothing: the drawing comes back with the note", async () => {
  const { editor } = await open();
  await type(editor, "Plan\nwords");
  await pause();
  const old = [...server.drafts.keys()][0]!;
  words.keep("home", "drawing", inNote(old), "the drawing");
  await type(editor, "Plan\nwords and more");
  let arrive = () => undefined as void;
  wait = new Promise<void>((done) => (arrive = done));
  await pause();
  press("Delete");
  press("Delete");
  arrive();
  await screen.findByText("Deleted “Plan”");
  await act(() => vi.advanceTimersByTimeAsync(0));
  undo();
  await screen.findByText("“Plan” is back, for only you");
  expect(stored()).toEqual(["Plan\nwords and more"]);
  expect(words.all("home", "drawing")).toEqual([[inNote([...server.drafts.keys()][0]!), "the drawing"]]);
});

it("a note with nothing in it goes without an Undo", async () => {
  const { editor } = await open();
  await type(editor, "Plan");
  await pause();
  await type(editor, "");
  press("Delete");
  await screen.findByText("Deleted");
  expect(document.querySelector(".toast button")).toBeNull();
  expect(server.drafts.size).toBe(0);
});
