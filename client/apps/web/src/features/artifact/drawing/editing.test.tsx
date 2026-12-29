// What the editor starts from, and what it says of a shape the server doesn't take.
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import type { ThreadView } from "@cadenza/app-transport/api";
import { KeyProvider } from "../../../app/keys.tsx";
import { notesStartPref } from "../../../app/notePrefs.ts";
import { libItem, libPage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { access, openArtifact, ownView } from "../test/setup.tsx";

const board = vi.hoisted(() => ({ scene: { elements: [] as unknown[], files: {} } }));
beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());
vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    Canvas: ({ change, scene, mark }: { change: (s: unknown) => void; scene: { from?: string }; mark?: { id: string } }) => (
      <button data-from={scene.from} data-mark={mark?.id} onClick={() => change(board.scene)}>
        Draw
      </button>
    ),
    pictures: async () => ({ png: async () => new Blob(), light: "<svg/>", dark: "<svg/>", upload: async () => ({ box: [0, 0, 12, 12] }) }),
  }),
}));
vi.mock("./scene.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./scene.ts")>()),
  readScene: async (file: { sha256: string }) => ({ elements: [], files: {}, from: file.sha256 }),
}));
const source = (sha256: string) => ({
  name: "map.excalidraw",
  type: "application/octet-stream",
  size: 10,
  sha256,
  drawing: { shapes: 1, svg: "s" },
});
function drawingOf(...versions: string[]): ThreadView {
  const view = ownView("upload", { kind: "drawing" });
  const [first] = view.posts;
  view.posts = versions.map((sha, i) => ({ ...first!, id: `p_${i + 1}`, seq: i + 1, attachments: [{ index: 0, file: source(sha) }] }));
  return view;
}
const drawings = { "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }) };

it.each([
  [{ type: "embeddable", link: "https://youtu.be/abc" }, {}, "The web page https://youtu.be/abc can't be saved in a drawing."],
  [{ type: "iframe" }, {}, "A web page can't be saved in a drawing."],
  [
    { type: "image", fileId: "f" },
    { f: { dataURL: "data:image/svg+xml;base64,YQ==" } },
    "A picture of type SVG can't be saved in a drawing.",
  ],
  [{ type: "rectangle", link: "/docs" }, {}, "The link /docs can't be saved in a drawing."],
])("names a shape that can't be saved, shows it, and saves once it is gone: %o", async (shape, files, words) => {
  const { f, services } = openArtifact(drawingOf("j"), {
    ...drawings,
    "POST /api/v1/artifacts/t1/drawing": () => ({ body: { artifact_id: "t1", version: 2 } }),
  });
  services.upload = async () => [source("k")];
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  board.scene = {
    elements: [
      { id: "ok", type: "rectangle" },
      { id: "bad", ...shape },
    ],
    files,
  };
  fireEvent.click(await screen.findByRole("button", { name: "Draw" }));
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  expect((await screen.findByRole("alert")).textContent).toContain(words);
  expect(screen.getByRole("button", { name: "Draw" }).dataset.mark).toBe("bad");
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(0);
  board.scene = { elements: [{ id: "ok", type: "rectangle" }], files };
  fireEvent.click(screen.getByRole("button", { name: "Draw" }));
  fireEvent.click(screen.getByRole("button", { name: "Done" }));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
});

/** Opens the artifact as a browser that read it before: that copy shows until `answer` is there. */
async function reopen(answer: () => Promise<{ status?: number; body?: ThreadView }>) {
  let first = true;
  const { services } = makeServices({
    ...drawings,
    "GET /api/v1/threads/t1": () => (first ? { body: drawingOf("old") } : answer()),
    "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    "GET /api/v1/artifacts/t1/access": () => ({ body: access() }),
  });
  await services.sync.openThread("t1");
  first = false;
  renderWith(
    <KeyProvider>
      <ArtifactPage id="t1" />
    </KeyProvider>,
    services,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  await screen.findByRole("dialog", { name: "Drawing" });
}

it("begins Edit from the version the server has, not the one this browser remembers", async () => {
  let answer!: () => void;
  const asked = new Promise<void>((done) => (answer = done));
  await reopen(async () => {
    await asked;
    return { body: drawingOf("old", "new") };
  });
  // Time for an editor that doesn't wait to open on what it remembers.
  await act(async () => void (await new Promise((done) => setTimeout(done))));
  answer();
  const canvas = await screen.findByRole("button", { name: "Draw" });
  expect(document.querySelector(".draw-bar [role=status]")?.textContent).toBe("Saved · version 2");
  expect(canvas.dataset.from).toBe("new");
});

it("begins Edit from the remembered version when the server can't be reached", async () => {
  await reopen(async () => ({ status: 503 }));
  expect((await screen.findByRole("button", { name: "Draw" })).dataset.from).toBe("old");
});

const upload = (...attachments: { name: string; type: string }[]) => {
  const view = ownView("upload");
  view.posts[0]!.attachments = attachments.map((f, index) => ({ index, file: { ...f, size: 10, sha256: `f${index}` } }));
  return view;
};
const picture = { name: "drawing.png", type: "image/png" };
const scene = { name: "drawing.excalidraw", type: "application/octet-stream" };
const photo = { name: "photo.png", type: "image/png" };

it.each(["owner", "level"] as const)(
  "numbers a second drawing made from the same thing, only yours with New notes on %s",
  async (start) => {
    notesStartPref.set(start);
    const { services, f } = openArtifact(upload(scene), {
      ...drawings,
      "GET /api/v1/library": () =>
        libPage([libItem("a", { title: "Copy rules (drawing)" }), libItem("b", { title: "Copy rules (drawing 2)" })]),
      "POST /api/v1/artifacts/drawings": () => ({ body: { artifact_id: "t9", version: 1 } }),
    });
    services.upload = async () => [source("k")];
    await act(async () => void (await services.library.reload()));
    fireEvent.click(await screen.findByRole("button", { name: "Edit as drawing" }));
    await screen.findByRole("button", { name: "Draw" });
    expect(document.querySelector(".draw-bar [role=status]")?.textContent).toBe("Not saved yet · only you");
    fireEvent.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/drawings")).toHaveLength(1));
    notesStartPref.set("owner");
    expect(f.of("POST", "/api/v1/artifacts/drawings")[0]?.body).toMatchObject({
      title: "Copy rules (drawing 3)",
      rule: "owner",
      hidden: true,
    });
  },
);

it("shows a drawing opened from a file as its picture, without what is inside it", async () => {
  const view = upload(picture, scene, photo);
  view.origin = { from: "Mai", fingerprint: "ab", version: 1, exported_at: 1 } as unknown as ThreadView["origin"];
  openArtifact(view, drawings);
  await screen.findByRole("button", { name: "Edit as drawing" });
  await waitFor(() => expect(document.querySelectorAll(".post-body .cz-attachment")).toHaveLength(1));
  expect(document.querySelector(".post-body")?.textContent).not.toContain("drawing.excalidraw");
});

const unseen = (...files: { name: string; type: string; drawing?: object }[]) => {
  const view = upload(...files);
  view.origin = { from: "Mai", fingerprint: "ab", version: 1, exported_at: 1 } as unknown as ThreadView["origin"];
  return view;
};

it("draws a drawing that came from a file without its picture, stores the picture, and exports it with it", async () => {
  vi.stubGlobal("IntersectionObserver", undefined);
  let stored!: () => void;
  const storing = new Promise<void>((done) => (stored = done));
  const { f } = openArtifact(unseen({ ...scene, drawing: { shapes: 1 } }), {
    ...drawings,
    "POST /api/v1/artifacts/t1/drawing/pictures": async () => {
      await storing;
      return { body: {} };
    },
    "POST /api/v1/artifacts/t1/export": () => ({ status: 503 }),
  });
  await screen.findByRole("button", { name: "Edit as drawing" });
  await waitFor(() => expect(document.querySelectorAll(".post-body img")).toHaveLength(1));
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/drawing/pictures")).toHaveLength(1));
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  fireEvent.click(await screen.findByRole("menuitem", { name: /Export as a file/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Save file" }));
  await act(async () => void (await new Promise((done) => setTimeout(done))));
  expect(f.of("POST", "/api/v1/artifacts/t1/export")).toHaveLength(0);
  stored();
  await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/export")).toHaveLength(1));
});

it("shows a drawing from a file once, after its picture was stored, as drawings are shown", async () => {
  const view = unseen(picture, { ...scene, drawing: { shapes: 1, svg: "s", svg_dark: "d", png: "f0" } });
  openArtifact(view, drawings);
  await screen.findByRole("button", { name: "Edit as drawing" });
  await waitFor(() => expect(document.querySelectorAll(".post-body .cz-attachment")).toHaveLength(1));
  expect(document.querySelector(".post-body")?.textContent).not.toContain("drawing.excalidraw");
  // The drawing itself, which also has a dark side, not the picture file beside it.
  expect(document.querySelector(".post-body img")?.getAttribute("alt")).toBe(`${view.posts[0]!.title} · version 1`);
});

it("keeps every file of an upload you put together yourself", async () => {
  openArtifact(upload(picture, scene, photo), drawings);
  await screen.findByRole("button", { name: "Edit as drawing" });
  expect(document.querySelectorAll(".post-body .cz-attachment")).toHaveLength(3);
});
