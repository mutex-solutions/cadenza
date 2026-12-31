// The same drawing more than once in a note: each picture has one button, which opens and changes the drawing above it.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import type { FileRef } from "@cadenza/app-transport/api";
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

const scene = (name: string, sha256 = "old"): FileRef => ({ name, type: "application/octet-stream", size: 10, sha256 });
const picture = (of: string): FileRef => ({ name: `drawing-${of}.webp`, type: "image/webp", size: 10, sha256: `picture-${of}` });
const said = (files: FileRef[]) => files.map((f) => `${f.name}:${f.sha256}`);

/** Opens a note as the server gives it: its pictures name their file by its contents alone. */
async function open(body: string, files: FileRef[], pictures: number) {
  const view = ownView("canvas");
  const post = view.posts[0]!;
  post.summary = body;
  post.summary_html = `<p>${'<img src="cadenza-file:old" alt="Map">'.repeat(pictures)}</p>`;
  post.attachments = files.map((file, index) => ({ index, file }));
  const note = { body, files, version: 1 };
  const { services } = openArtifact(view, {
    "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
    "GET /api/v1/artifacts/t1/note": () => ({ body: note }),
    "POST /api/v1/artifacts/t1/note": ({ body: sent }: { body: unknown }) => {
      const { body, files } = sent as { body: string; files: FileRef[] };
      Object.assign(note, { body, files, version: note.version + 1 });
      return { body: { artifact_id: "t1", version: note.version } };
    },
  });
  services.upload = async (up) =>
    up.map((f) => (f.name.endsWith(".png") ? { ...picture("new"), name: f.name } : { ...scene(f.name), sha256: "new" }));
  await screen.findAllByRole("button", { name: "Edit drawing: Map" });
  return note;
}
const buttons = () => screen.getAllByRole("button", { name: "Edit drawing: Map" });

async function edit(note: { version: number }, nth: number) {
  fireEvent.click(buttons()[nth]!);
  fireEvent.click(await screen.findByText("Draw"));
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await waitFor(() => expect(note.version).toBe(2));
}

const [a, b, c] = [scene("map.excalidraw"), scene("copy.excalidraw"), scene("third.excalidraw")];
const shown = (...files: FileRef[]) => files.map((f) => `![Map](${f.name})`).join("\n\n");

for (const [what, body, files, order] of [
  ["twice", shown(a, b), [a, picture("old"), b], [a, b]],
  ["three times", shown(a, b, c), [a, picture("old"), b, c], [a, b, c]],
  ["twice, the later file first in the text", shown(b, a), [a, picture("old"), b], [b, a]],
  ["twice, named in code before", `\`${shown(b)}\`\n\n\`\`\`\n${shown(b)}\n\`\`\`\n\n${shown(a, b)}`, [a, picture("old"), b], [a, b]],
  ["twice, without its picture", shown(a, b), [a, b], [a, b]],
] as const)
  for (const [nth, file] of order.entries())
    it(`the same drawing ${what}: button ${nth + 1} of ${order.length} changes only its own`, async () => {
      const note = await open(body, [...files], order.length);
      expect(buttons()).toHaveLength(order.length);
      for (const img of document.querySelectorAll(".post-summary img"))
        expect(img.nextElementSibling?.getAttribute("aria-label")).toBe("Edit drawing: Map");
      await edit(note, nth);
      expect(note.body).toBe(body);
      expect(said(note.files.filter((f) => f.name.endsWith(".excalidraw")))).toEqual(
        said([...order].sort((x, y) => files.indexOf(x) - files.indexOf(y)).map((f) => (f === file ? { ...f, sha256: "new" } : f))),
      );
      expect(said(note.files)).toContain("drawing-new.png:picture-new");
      // The others still need theirs.
      if (what !== "twice, without its picture") expect(said(note.files)).toContain("drawing-old.webp:picture-old");
    });

for (const nth of [0, 1])
  it(`a text that names both by their contents: button ${nth + 1} changes the picture above it`, async () => {
    const note = await open("![Map](cadenza-file:old)\n\n![Map](cadenza-file:old)", [a, picture("old"), b], 2);
    expect(buttons()).toHaveLength(2);
    await edit(note, nth);
    expect(note.body.match(/cadenza-file:\w+/g)).toEqual(
      nth ? ["cadenza-file:old", "cadenza-file:new"] : ["cadenza-file:new", "cadenza-file:old"],
    );
    expect(note.files.find((f) => f.sha256 === "new")?.name).toBe(nth ? b.name : a.name);
  });

for (const [nth, file] of [a, b].entries())
  it(`places written apart from the pictures: button ${nth + 1} still changes only its own`, async () => {
    const note = await open("![Map][m]\n\n![Map][c]\n\n[m]: map.excalidraw\n[c]: copy.excalidraw", [a, picture("old"), b], 2);
    expect(buttons()).toHaveLength(2);
    await edit(note, nth);
    expect(note.files.filter((f) => f.sha256 === "new").map((f) => f.name)).toEqual([file.name]);
  });

it("one drawing shown at two places is one drawing: both change, with one new picture", async () => {
  const note = await open(shown(a, a), [a, picture("old")], 2);
  expect(buttons()).toHaveLength(2);
  await edit(note, 1);
  expect(said(note.files)).toEqual(["map.excalidraw:new", "drawing-new.png:picture-new"]);
});

it("two files of one name and the same contents: the text shows the first, and that one changes", async () => {
  const note = await open(shown(a, a), [a, picture("old"), { ...a }], 2);
  expect(buttons()).toHaveLength(2);
  await edit(note, 1);
  expect(said(note.files)).toEqual([
    "map.excalidraw:new",
    "drawing-old.webp:picture-old",
    "map.excalidraw:old",
    "drawing-new.png:picture-new",
  ]);
});

it("a drawing changed into the other one shares its picture again", async () => {
  const note = await open(shown(a), [a, picture("old"), scene("copy.excalidraw", "new"), picture("new")], 1);
  await edit(note, 0);
  expect(said(note.files)).toEqual(["map.excalidraw:new", "copy.excalidraw:new", "drawing-new.webp:picture-new"]);
});

it("a note full of files still takes the changed drawing", async () => {
  const others = Array.from({ length: 17 }, (_, i) => ({ ...picture(`x${i}`), name: `p${i}.webp` }));
  const note = await open(shown(a, b), [a, picture("old"), b, ...others], 2);
  await edit(note, 1);
  expect(note.files).toHaveLength(20);
  expect(said(note.files)).toContain("copy.excalidraw:new");
});
