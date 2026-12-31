// A drawing inside a note whose words are being written elsewhere: it waits on this device, and one press puts it in.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import type { FileRef } from "@cadenza/app-transport/api";
import { words } from "../../../app/unsentStore.ts";
import { openArtifact, ownView } from "../test/setup.tsx";

beforeEach(() => localStorage.clear());
vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    Canvas: ({ change }: { change: (s: unknown) => void }) => (
      <button onClick={() => change({ elements: [{ id: "mine", type: "rectangle" }], files: {} })}>Draw</button>
    ),
    pictures: async () => ({ png: async () => new Blob() }),
  }),
}));
vi.mock("./scene.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./scene.ts")>()),
  readScene: async () => ({ elements: [], files: {} }),
}));

const map = (sha256: string): FileRef => ({ name: "map.excalidraw", type: "application/octet-stream", size: 10, sha256 });
interface Save {
  body: string;
  files: FileRef[];
  base_version: number;
}

/** A note with a drawing, by the server's rules: a save over an unseen version is refused first, then one while somebody writes. */
async function drawInNote() {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  post.summary = "Around ![Map](map.excalidraw) here";
  post.summary_html = '<p>Around <img src="cadenza-file:old" alt="Map"> here</p>';
  post.attachments = [{ index: 0, file: map("old") }];
  const note = { body: post.summary, files: [map("old")], version: 1 };
  const at = { writing: true, lose: false };
  const refuse = (reason: string, message: string) => ({ status: 409, body: { error: { kind: "conflict", reason, message } } });
  const app = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "GET /api/v1/artifacts/t1/note": () => ({ body: note }),
    "POST /api/v1/artifacts/t1/note": ({ body }: { body: unknown }) => {
      const sent = body as Save;
      if (sent.base_version !== note.version) return refuse("stale", "you changed the note meanwhile");
      if (at.writing) return refuse("writing", "you are writing in this note in another window");
      Object.assign(note, { body: sent.body, files: sent.files, version: note.version + 1 });
      if (at.lose) return { status: 503, body: {} };
      return { body: { artifact_id: "t1", version: note.version } };
    },
  });
  app.services.upload = async (files) => files.map((f) => ({ ...map(f.name.endsWith(".png") ? "picture" : "mine"), name: f.name }));
  fireEvent.click(await screen.findByRole("button", { name: "Edit drawing: Map" }));
  fireEvent.click(await screen.findByText("Draw"));
  return { ...app, note, at };
}
const kept = () => words.read("home", "drawing", "t1/map.excalidraw");
const board = () => screen.queryByRole("dialog", { name: "Drawing" });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const putIn = () => screen.queryByRole("button", { name: "Put it in" });

for (const way of ["Done", "Back", "Escape after Save"])
  it(`${way} closes a drawing whose note is being written elsewhere, and the note says that it waits`, async () => {
    const { note } = await drawInNote();
    expect(putIn()).toBeNull();
    if (way === "Escape after Save") {
      press("Save");
      await screen.findByText("Note in use elsewhere · kept on this device");
      fireEvent.keyDown(screen.getByText("Draw"), { key: "Escape" });
    } else press(way);
    await waitFor(() => expect(board()).toBeNull());
    expect(kept()).toContain('"mine"');
    expect(note.version).toBe(1);
    expect(screen.getByText(/^Your drawing waits on this device/).closest("[hidden]")).toBeNull();
    expect(putIn()).toBeTruthy();
  });

it("puts a waiting drawing in with one press, once, beside the words written meanwhile", async () => {
  const { note, at, f } = await drawInNote();
  press("Done");
  await waitFor(() => expect(putIn()).toBeTruthy());

  press("Put it in");
  const line = await screen.findByText(/still being edited/);
  expect(kept()).toContain('"mine"');
  // In the place of the words that were there: nothing under it moves.
  expect(screen.getByText(/^Your drawing waits on this device/).hidden).toBe(true);
  expect(line.nextElementSibling).toBe(putIn());
  const another = "other/drawing/map";
  window.dispatchEvent(new StorageEvent("storage", { key: another }));
  expect(line.textContent).toMatch(/still being edited/);

  Object.assign(note, { body: `${note.body}\nWritten on the phone`, version: 2 });
  at.writing = false;
  press("Put it in");
  await waitFor(() => expect(kept()).toBeNull());
  expect(note).toMatchObject({ version: 3, body: "Around ![Map](map.excalidraw) here\nWritten on the phone" });
  expect(note.files.map((one) => one.sha256)).toEqual(["mine", "picture"]);
  await waitFor(() => expect(putIn()).toBeNull());
  expect(f.of("POST", "/api/v1/artifacts/t1/note")).toHaveLength(3);
});

it("makes no second version when the answer to the press was lost", async () => {
  const { note, at } = await drawInNote();
  press("Done");
  await waitFor(() => expect(putIn()).toBeTruthy());
  Object.assign(at, { writing: false, lose: true });
  press("Put it in");
  await screen.findByText("The server didn't respond. Try again.");
  expect(note.version).toBe(2);
  expect(kept()).toContain('"mine"');
  at.lose = false;
  press("Put it in");
  await waitFor(() => expect(kept()).toBeNull());
  expect(note.version).toBe(2);
});

it("never puts a waiting drawing over one somebody else drew meanwhile", async () => {
  const { note, at } = await drawInNote();
  press("Done");
  await waitFor(() => expect(putIn()).toBeTruthy());
  Object.assign(note, { files: [map("theirs")], version: 2 });
  at.writing = false;
  press("Put it in");
  await screen.findByText(/saved while you were drawing/);
  expect(note.files.map((one) => one.sha256)).toEqual(["theirs"]);
  expect(kept()).toContain('"mine"');
});

for (const gone of [true, false])
  it(`${gone ? "leads to the note's text when" : "says nothing more while"} the place of a waiting drawing is ${gone ? "gone" : "there"}`, async () => {
    words.keep(
      "home",
      "drawing",
      "t1/map.excalidraw",
      JSON.stringify({ title: "Trip", version: 1, retry: "r", scene: { elements: [], files: {} } }),
    );
    const view = ownView("canvas");
    const post = view.posts[0]!;
    post.summary = gone ? "Around here" : "Around ![Map](cadenza-file:old) here";
    post.summary_html = `<p>Around ${gone ? "" : '<img src="cadenza-file:old" alt="Map">'} here</p>`;
    post.attachments = gone ? [] : [{ index: 0, file: map("old") }];
    openArtifact(view, { "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }) });
    await screen.findByText(/Around/);
    const line = screen.queryByText(/taken out of this note/);
    if (!gone) return expect(line).toBeNull();
    expect(line).not.toBeNull();
    const link = line!.querySelector("a")!;
    expect(link.getAttribute("href")).toBe("/a/t1/edit");
    // "Open" is the drawing, beside the note's text.
    expect(link.textContent).toBe("Edit note");
  });
