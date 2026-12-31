// A new drawing that waits in this browser until its note can take it. The whole way in a browser: e2e drawing-note.spec.ts.
import { noteServer, type Call } from "@cadenza/app-state/test/notes";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { Services } from "../../../app/services.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { onKeptDrawing } from "../drawing/keptRequests.ts";
import LibraryPage from "../../library/LibraryPage.tsx";
import NotePage from "./NotePage.tsx";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));
vi.mock("../drawing/loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    Canvas: ({ change }: { change: (s: unknown) => void }) => (
      <button onClick={() => change({ elements: [{ id: "a", type: "rectangle" }], files: {} })}>Draw</button>
    ),
    pictures: async () => ({ png: async () => new Blob() }),
  }),
}));

const others = ({ path }: Call) =>
  ({
    "/api/v1/version": { body: { features: ["drawings"] } },
    "/api/v1/events": { body: { events: [], last: 1 } },
    "/api/v1/library": { body: { items: [], total: 0 } },
    "/api/v1/shared": { body: { items: [] } },
  })[path];
let server = noteServer(others);
let shas = 0;
const upload: Services["upload"] = async (files) =>
  files.map((f) => ({ sha256: `s${++shas}`, size: f.size, type: f.type || "application/octet-stream", name: f.name }));

const services = (over: Partial<Services> = {}) =>
  Object.assign(makeServices({}, { fetch: server.fetch }).services, { upload, resolveFile: async (sha: string) => `blob:${sha}` }, over);

async function open(at: { id?: string; draftId?: string } = {}, over?: Partial<Services>) {
  const before = made.length;
  const view = renderWith(<NotePage {...at} />, services(over));
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { ...view, editor };
}

/** What a browser holds of a drawing for a note, as every version so far kept it. */
const keep = (note: string) =>
  words.keep(
    "home",
    "drawing",
    `insert/${note}`,
    JSON.stringify({ title: "New drawing", version: 0, retry: "r", scene: { elements: [{ id: "a", type: "rectangle" }], files: {} } }),
  );
const kept = () => words.all("home", "drawing").map(([name]) => name);
const strip = () => screen.queryByRole("group", { name: "Drawing not saved" });
const inText = (editor: FakeEditor) => editor.text().split(".excalidraw)").length - 1;

/** A note that was left: it has a version, and its draft another id. */
async function leftNote() {
  const { client } = services();
  const { id, revision } = await client.call("draft-save", {
    body: { new_id: "d_trip", title: "Trip", body: "The station.", live: true, only_you: true },
  });
  await client.call("draft-publish", { params: { id }, query: { revision, keep: true } });
  expect(server.drafts.size).toBe(1);
  expect(server.drafts.get(id)?.artifact_id).toBe("t_1");
  expect(server.versions("t_1")).toEqual(["The station."]);
  return id;
}

beforeEach(() => {
  localStorage.clear();
  server = noteServer(others);
  history.replaceState(null, "", "/new");
});
afterEach(cleanup);

it("finds a drawing kept under the note's draft once the note has its own id, and puts it in once", async () => {
  keep(await leftNote());
  const { editor } = await open({ id: "t_1" });
  await waitFor(() => expect(strip()).not.toBeNull());
  expect(document.querySelector(".cz-note-status")?.textContent).toBe("Not saved yet");
  const button = screen.getByRole("button", { name: "Put it in" });
  fireEvent.click(button);
  fireEvent.click(button);
  await waitFor(() => expect(strip()).toBeNull());
  expect(inText(editor)).toBe(1);
  expect(kept()).toEqual([]);
  // Closing the tab now loses nothing: the text with the drawing is here.
  expect(JSON.stringify(words.all("home", "note"))).toContain(".excalidraw");
});

it("shows the drawing itself from the moment it is in the text, not its Markdown", async () => {
  keep(await leftNote());
  // The server gives no picture yet.
  const { editor } = await open({ id: "t_1" }, { resolveFile: () => new Promise(() => {}) });
  const insert = editor.insertPicture;
  const seen: unknown[] = [];
  editor.insertPicture = (name, description) => {
    seen.push(editor.options.pictureUrl?.(name));
    insert(name, description);
  };
  fireEvent.click(await screen.findByRole("button", { name: "Put it in" }));
  await waitFor(() => expect(strip()).toBeNull());
  expect(seen).toEqual([expect.stringMatching(/^data:/)]);
});

/** A changed drawing of t_1 that waits here. The save before the last strokes had no answer. */
const keepChanged = () => {
  const scene = (id: string) => ({ elements: [{ id, type: "rectangle" }], files: {} });
  const draft = { id: "t_1", title: "Trip", version: 1, from: "old", retry: "r2", scene: scene("newest"), waits: true };
  words.keep(
    "home",
    "drawing",
    "t_1/map.excalidraw",
    JSON.stringify({ ...draft, sent: { ...draft, retry: "r1", scene: scene("before") } }),
  );
};

it("offers a changed drawing whose place was removed, and puts its newest strokes in at the caret", async () => {
  await leftNote();
  keepChanged();
  const went: string[] = [];
  const { editor } = await open(
    { id: "t_1" },
    {
      upload: async (files) => {
        for (const f of files) if (f.name.endsWith(".excalidraw")) went.push(await f.text());
        return upload(files);
      },
    },
  );
  await screen.findByRole("group", { name: "Drawing not saved" }, { timeout: 2000 });
  expect(strip()!.textContent).toContain("A drawing you changed was taken out of this note.");
  fireEvent.click(screen.getByRole("button", { name: "Put it in" }));
  await waitFor(() => expect(strip()).toBeNull());
  expect(inText(editor)).toBe(1);
  expect(went).toHaveLength(1);
  expect(went[0]).toContain('"newest"');
  expect(kept()).toEqual([]);
});

it("doesn't offer a changed drawing that still has its place", async () => {
  await leftNote();
  keepChanged();
  const { editor } = await open({ id: "t_1" });
  await screen.findByRole("group", { name: "Drawing not saved" }, { timeout: 2000 });
  await act(() => editor.type("Trip\nThe station.\n![Map](map.excalidraw)"));
  await waitFor(() => expect(strip()).toBeNull());
  expect(kept()).toEqual(["t_1/map.excalidraw"]);
});

it("puts nothing in twice when two pages of the note try at once", async () => {
  keep(await leftNote());
  let answer = () => {};
  const waits = new Promise<void>((go) => (answer = go));
  const { editor } = await open({ id: "t_1" }, { upload: async (files) => waits.then(() => upload(files)) });
  fireEvent.click(await screen.findByRole("button", { name: "Put it in" }));
  // The other page was first.
  for (const name of kept()) words.drop("home", "drawing", name);
  await act(async () => answer());
  await waitFor(() => expect(strip()).toBeNull());
  expect(inText(editor)).toBe(0);
});

it("keeps a drawing whose page was left while it was on its way", async () => {
  let answer = () => {};
  const waits = new Promise<void>((go) => (answer = go));
  const asked = vi.fn(async (files: File[]) => waits.then(() => upload(files)));
  await open({}, { upload: asked });
  fireEvent.click(await screen.findByRole("button", { name: "New drawing" }));
  fireEvent.click(await screen.findByText("Draw"));
  fireEvent.click(screen.getByText("Done"));
  await waitFor(() => expect(asked).toHaveBeenCalled());
  cleanup();
  await act(async () => answer());
  await act(() => new Promise((go) => setTimeout(go)));
  expect(kept()).toHaveLength(1);
});

it("doesn't put a drawing in on its own while the person draws and the connection comes back", async () => {
  const asked = vi.fn(upload);
  await open({}, { upload: asked });
  fireEvent.click(await screen.findByRole("button", { name: "New drawing" }));
  fireEvent.click(await screen.findByText("Draw"));
  await act(async () => void fireEvent(window, new Event("online")));
  expect(asked).not.toHaveBeenCalled();
  expect(screen.getByText("Draw")).toBeTruthy();
});

it("opens the note of a kept drawing from the library, and the drawing itself when the note is gone", async () => {
  const draft = await leftNote();
  keep(draft);
  const asked: string[] = [];
  const off = onKeptDrawing(({ name }) => asked.push(name));
  try {
    renderWith(<LibraryPage />, services());
    const row = await screen.findByRole("button", { name: "New drawing, not saved" });
    expect(row.textContent).toContain("Drawing in a note · not saved");
    fireEvent.click(row);
    await waitFor(() => expect(location.pathname).toBe("/a/t_1/edit"));
    expect(asked).toEqual([]);
    server.drafts.clear();
    fireEvent.click(row);
    await waitFor(() => expect(asked).toEqual([`insert/${draft}`]));
  } finally {
    off();
  }
});
