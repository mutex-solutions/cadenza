// A save that was stored but not answered, and what happened elsewhere before this browser came back.
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeAll, beforeEach, expect, it, vi } from "vitest";
import { ApiError } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { KeyProvider } from "../../../app/keys.tsx";
import { navigate } from "../../../app/router.tsx";
import { fullStorage, libItem, libPage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { unsavedKept } from "../../../app/unsentWords.ts";
import { lostHere } from "../../../app/useAskSignOut.tsx";
import { loadLate } from "../../library/lazy.tsx";
import LibraryPage from "../../library/LibraryPage.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { access, ownView } from "../test/setup.tsx";
import { withTabLocks } from "../test/tabLocks.ts";
import { UploadHost } from "../upload/UploadHost.tsx";
import { EditorWindow } from "./EditorWindow.tsx";
import { openKeptDrawing } from "./keptRequests.ts";
// Loaded with the file: their first load is not what a test here waits for.
import "./DrawingEditor.tsx";
import KeptDrawing from "./KeptDrawing.tsx";

const board = vi.hoisted(() => ({ shapes: [] as string[] }));
beforeAll(async () => void (await loadLate()));
beforeEach(() => localStorage.clear());
vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    Canvas: ({ change, scene }: { change: (s: unknown) => void; scene: { elements: { id: string }[] } }) => (
      <button
        data-shapes={scene.elements.map((e) => e.id).join()}
        onClick={() => change({ elements: board.shapes.map((id) => ({ id, type: "rectangle" })), files: {} })}
      >
        Draw
      </button>
    ),
    pictures: async () => ({ png: async () => new Blob(), light: "<svg/>", dark: "<svg/>", upload: async () => ({ box: [0, 0, 12, 12] }) }),
  }),
}));
// A stored scene is named by its shapes.
vi.mock("./scene.ts", async (importOriginal) => ({
  ...(await importOriginal<typeof import("./scene.ts")>()),
  readScene: async ({ sha256 }: FileRef) => ({ elements: sha256.split(",").map((id) => ({ id, type: "rectangle" })), files: {} }),
}));
const source = (sha256: string) => ({
  name: "map.excalidraw",
  type: "application/octet-stream",
  size: 10,
  sha256,
  drawing: { shapes: 1, svg: "s" },
});

interface Save {
  file: FileRef;
  base_version: number;
  save_id: string;
}
interface First {
  file: FileRef;
  title: string;
  retry_id: string;
}

/** One drawing, t1, by the server's rules. The answer to the next save, or to the first one, is lost when `lose` is set. */
function server(versions: string[], lose = true) {
  let title = "Plan";
  let first = "";
  const answered = () => {
    const status = lose ? 503 : 200;
    lose = false;
    return { status, body: { artifact_id: "t1", version: versions.length } };
  };
  const view = () => {
    const made = ownView("upload", { kind: "drawing", title });
    const [post] = made.posts;
    made.posts = versions.map((sha, i) => ({ ...post!, id: `p_${i + 1}`, seq: i + 1, attachments: [{ index: 0, file: source(sha) }] }));
    return made;
  };
  const open = () => {
    const made = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["drawings"] } }),
      "GET /api/v1/library": () => libPage(versions.length ? [libItem("t1", { title, kind: "drawing", author: "owner" })] : []),
      "GET /api/v1/shared": () => ({ body: { items: [] } }),
      "GET /api/v1/threads/t1": () => ({ body: view() }),
      "POST /api/v1/threads/t1/read": () => ({ body: {} }),
      "GET /api/v1/artifacts/t1/access": () => ({ body: access() }),
      "POST /api/v1/artifacts/t1/rename": ({ body }) => {
        ({ title } = body as { title: string });
        return { body: {} };
      },
      "POST /api/v1/artifacts/drawings": ({ body }) => {
        const sent = body as First;
        if (first && first !== sent.retry_id) return { status: 500 };
        if (!first) versions.push(sent.file.sha256);
        first = sent.retry_id;
        title = sent.title;
        return answered();
      },
      "POST /api/v1/artifacts/t1/drawing": ({ body }) => {
        const sent = body as Save;
        if (sent.file.sha256 !== versions.at(-1)) {
          if (sent.base_version !== versions.length)
            return { status: 409, body: { error: { kind: "conflict", reason: "stale", message: "changed" } } };
          versions.push(sent.file.sha256);
        }
        return answered();
      },
    });
    made.services.upload = async (files) =>
      Promise.all(
        files.map(async (f) => source((JSON.parse(await f.text()) as { elements: { id: string }[] }).elements.map((e) => e.id).join())),
      );
    return made;
  };
  return { versions, open };
}
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));
const draw = (...shapes: string[]) => {
  board.shapes = shapes;
  press("Draw");
};
const showPage = (services: ReturnType<typeof makeServices>["services"]) =>
  renderWith(
    <KeyProvider>
      <ArtifactPage id="t1" />
    </KeyProvider>,
    services,
  );
const edit = async () => {
  fireEvent.click(await screen.findByRole("button", { name: "Edit" }));
  return screen.findByRole("button", { name: "Draw" });
};

/** Version 2 was stored without an answer, b was drawn after it, and then somebody else saved version 3. */
async function theirsCame() {
  const { versions, open } = server(["old"]);
  const before = open();
  showPage(before.services);
  await edit();
  draw("old", "a");
  press("Save");
  await screen.findByText("Not saved yet · trying again");
  draw("old", "a", "b");
  cleanup();
  expect(versions).toEqual(["old", "old,a"]);
  versions.push("old,a,theirs");
  const { services, f } = open();
  showPage(services);
  expect((await edit()).dataset.shapes, "the kept strokes, not the server's").toBe("old,a,b");
  press("Save them");
  await screen.findByText("Keep mine as version 4");
  const [lost] = before.f.of("POST", "/api/v1/artifacts/t1/drawing");
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing").map((r) => r.body)).toEqual([lost?.body]);
  expect(versions).toEqual(["old", "old,a", "old,a,theirs"]);
  return { versions, services };
}
const backAfterTheirs = async () => (await theirsCame()).versions;

it("asks when somebody saved after a save that was not answered, and keeps the newer strokes", async () => {
  const versions = await backAfterTheirs();
  expect(words.read("home", "drawing", "t1")).toContain('"b"');
  press("Keep mine as version 4");
  await screen.findByText("Saved · version 4");
  expect(versions).toEqual(["old", "old,a", "old,a,theirs", "old,a,b"]);
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

it("begins the next Edit from their version once it was chosen over the kept strokes", async () => {
  const versions = await backAfterTheirs();
  press("Use version 3");
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
  expect((await edit()).dataset.shapes).toBe("old,a,theirs");
  expect(document.querySelector(".draw-bar [role=status]")?.textContent).toBe("Saved · version 3");
  expect(versions).toHaveLength(3);
});

it("looks at the version it named, and asks anew when a newer one came before that one was used", async () => {
  const versions = await backAfterTheirs();
  versions.push("old,a,theirs,again");
  const look = vi.spyOn(window, "open").mockReturnValue(null);
  try {
    press("Look at version 3");
    expect(look).toHaveBeenCalledWith("/a/t1?post=p_3", "_blank", "noopener");
    press("Use version 3");
    await screen.findByText("Keep mine as version 5");
    expect(words.read("home", "drawing", "t1"), "nothing is given up before the answer").toContain('"b"');
    press("Look at version 4");
    expect(look).toHaveBeenLastCalledWith("/a/t1?post=p_4", "_blank", "noopener");
  } finally {
    look.mockRestore();
  }
  press("Use version 4");
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
  expect((await edit()).dataset.shapes).toBe("old,a,theirs,again");
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

/** The next look for the newest version waits: what is pressed or heard meanwhile comes first. */
function slowLook({ client }: ReturnType<typeof makeServices>["services"]) {
  const { call } = client;
  let go = () => {};
  const waits = new Promise<void>((done) => (go = done));
  client.call = (async (name: string, ...args: never[]) => {
    const out = await (call as (...all: unknown[]) => Promise<unknown>)(name, ...args);
    if (name === "thread-view") await waits;
    return out;
  }) as typeof call;
  return () => {
    client.call = call;
    return act(async () => go());
  };
}

it("keeps what was drawn when Keep mine was pressed while Use still looked for a newer one", async () => {
  const { versions, services } = await theirsCame();
  const answer = slowLook(services);
  press("Use version 3");
  press("Keep mine as version 4");
  await waitFor(() => expect(versions).toHaveLength(4));
  await answer();
  await screen.findByText("Saved · version 4");
  expect(screen.getByRole("button", { name: "Draw" })).toBeTruthy();
  expect(versions.at(-1)).toBe("old,a,b");
});

it("uses the version it named also when nobody can say whether there is a newer one", async () => {
  const { client } = (await theirsCame()).services;
  const { call } = client;
  client.call = ((name: string, ...args: never[]) =>
    name === "thread-view"
      ? Promise.reject(new ApiError("offline", "The server didn't respond", 0))
      : (call as (...all: unknown[]) => unknown)(name, ...args)) as typeof call;
  press("Use version 3");
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull());
  expect(words.read("home", "drawing", "t1")).toBeNull();
});

/** Draws a and saves without an answer, draws b when `newer`, and closes the page. */
async function newWithoutAnswer(made: ReturnType<ReturnType<typeof server>["open"]>, newer: boolean) {
  renderWith(<EditorWindow start={{ title: "", resolve: async () => "" }} close={() => {}} />, made.services);
  await screen.findByRole("button", { name: "Draw" });
  fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Train map" } });
  draw("a");
  press("Save");
  await screen.findByText("Not saved yet · trying again");
  if (newer) {
    fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Tram map" } });
    draw("a", "b");
  }
  cleanup();
  expect(words.read("home", "drawing", "new")).not.toBeNull();
}
const showLibrary = (services: ReturnType<typeof makeServices>["services"]) =>
  renderWith(
    <KeyProvider>
      <LibraryPage />
      <UploadHost />
    </KeyProvider>,
    services,
  );

it.each([
  ["had", false],
  ["never got", true],
])("shows a new drawing that the server %s once, when its first save got no answer", async (_, lost) => {
  const { versions, open } = server([]);
  const before = open();
  if (lost) {
    const call = before.services.client.call;
    before.services.client.call = ((name: string, ...args: never[]) =>
      name === "drawing-new"
        ? Promise.reject(new ApiError("offline", "The server didn't respond", 0))
        : (call as (...all: unknown[]) => unknown)(name, ...args)) as typeof call;
  }
  await newWithoutAnswer(before, false);
  expect(versions).toEqual(lost ? [] : ["a"]);
  showLibrary(open().services);
  expect(await screen.findByRole("link", { name: /^Train map/ })).toBeTruthy();
  await waitFor(() => expect(screen.queryByRole("button", { name: "Train map, not saved" })).toBeNull());
  expect(screen.getAllByRole("link", { name: /^Train map/ })).toHaveLength(1);
  expect(versions).toEqual(["a"]);
  expect(lostHere("Signing out")).toBe("");
});

it("keeps what was drawn after a first save without an answer, in the one row of that drawing", () =>
  withTabLocks(async () => {
    const { versions, open } = server([]);
    const before = open();
    await newWithoutAnswer(before, true);
    const { services, f } = open();
    showLibrary(services);
    expect(await screen.findByRole("link", { name: /^Tram map/ })).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button", { name: "Tram map, not saved" })).toBeNull());
    const [lost] = before.f.of("POST", "/api/v1/artifacts/drawings");
    expect(f.of("POST", "/api/v1/artifacts/drawings").map((r) => r.body)).toEqual([lost?.body]);
    expect(versions, "b waits for the person").toEqual(["a"]);
    expect(lostHere("Signing out")).toContain("1 drawing");
    cleanup();

    showPage(services);
    expect((await edit()).dataset.shapes).toBe("a,b");
    press("Save them");
    await screen.findByText("Saved · version 2");
    expect(versions).toEqual(["a", "a,b"]);
    expect(lostHere("Signing out")).toBe("");
  }));

/** One row for the drawing, which says that something waits, and its Edit offers it. */
async function oneRowThenEdit(services: ReturnType<typeof makeServices>["services"], versions: string[]) {
  showLibrary(services);
  const stored = await screen.findByRole("link", { name: /^Tram map/ });
  await waitFor(() => expect(stored.textContent).toContain("Not saved"));
  await waitFor(() => expect(screen.queryByRole("button", { name: "Tram map, not saved" })).toBeNull());
  expect(screen.getAllByRole("link", { name: /^Tram map/ })).toHaveLength(1);
  expect(versions, "b waits for the person").toEqual(["a"]);
  cleanup();
  showPage(services);
  expect((await edit()).dataset.shapes).toBe("a,b");
  expect(screen.getByText(/You have changes that aren't saved\./)).toBeTruthy();
}

it("keeps what was drawn after it in the one row of that drawing without tab locks too", async () => {
  const { versions, open } = server([]);
  await newWithoutAnswer(open(), true);
  await oneRowThenEdit(open().services, versions);
  press("Save them");
  await screen.findByText("Saved · version 2");
  expect(versions).toEqual(["a", "a,b"]);
  expect(lostHere("Signing out")).toBe("");
});

it.each([
  ["Save them", ["a", "a,b"]],
  ["Discard", ["a"]],
])("shows one row for a saved new drawing that was drawn on without tab locks, until the choice: %s", async (choice, after) => {
  const { versions, open } = server([], false);
  renderWith(<EditorWindow start={{ title: "", resolve: async () => "" }} close={() => {}} />, open().services);
  await screen.findByRole("button", { name: "Draw" });
  fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Tram map" } });
  draw("a");
  press("Save");
  await screen.findByText("Saved · version 1");
  // The page goes away without a word: leaving would send what waits.
  vi.spyOn(navigator, "onLine", "get").mockReturnValue(false);
  draw("a", "b");
  cleanup();
  vi.restoreAllMocks();
  expect(words.all("home", "drawing").map(([key]) => key)).toEqual(["copy/t1"]);
  const { services } = open();
  await oneRowThenEdit(services, versions);
  press(choice);
  await waitFor(() => expect(lostHere("Signing out")).toBe(""));
  await waitFor(() => expect(versions).toEqual(after));
  cleanup();
  showLibrary(services);
  expect((await screen.findByRole("link", { name: /^Tram map/ })).textContent).not.toContain("Not saved");
});

it.each([
  ["all of it is stored", false],
  ["later strokes went to the stored one", true],
])("opens the stored drawing when the answer came after its row was pressed: %s", (_, newer) =>
  withTabLocks(async () => {
    const { versions, open } = server([]);
    await newWithoutAnswer(open(), newer);
    const { services } = open();
    history.replaceState(null, "", "/");
    showLibrary(services);
    await waitFor(() => expect(words.read("home", "drawing", "new")).toBeNull());
    // The row was pressed before that, and the editor only opens now.
    act(() => openKeptDrawing({ name: "new", app: services, base: "", Window: KeptDrawing }));
    await waitFor(() => expect(location.pathname).toBe("/a/t1"));
    expect(screen.queryByRole("dialog", { name: "Drawing" })).toBeNull();
    expect(versions).toEqual(["a"]);
  }),
);

it("leaves a closed drawing's save alone after the server refused it", async () => {
  const { versions, open } = server(["old"]);
  const before = open();
  showPage(before.services);
  await edit();
  draw("old", "a");
  press("Save");
  await screen.findByText("Not saved yet · trying again");
  cleanup();
  versions.push("theirs");
  const { services, f } = open();
  showLibrary(services);
  await waitFor(() => expect(words.read("home", "drawing", "t1")).not.toContain('"sent"'));
  words.keep("home", "drawing", "copy/other", "{}");
  unsavedKept();
  await screen.findByRole("link", { name: /^Plan/ });
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(1);
  expect(versions).toEqual(["old", "old,a", "theirs"]);
  expect(words.read("home", "drawing", "t1")).toContain('"a"');
});

it("keeps a drawing open that neither the server nor this browser has, until the person chooses", async () => {
  const { open } = server(["old"]);
  const { services } = open();
  services.upload = () => Promise.reject(new TypeError("Failed to fetch"));
  showPage(services);
  history.replaceState(null, "", "/a/t1");
  await edit();
  fullStorage();
  draw("old", "a");
  const leaves = [() => press("Done"), () => navigate("/settings")];
  for (const go of leaves) {
    act(go);
    await screen.findByRole("dialog", { name: "Your changes aren't saved" });
    expect(screen.getByRole("button", { name: "Download" })).toBeTruthy();
    expect(location.pathname).toBe("/a/t1");
    press("Close");
    expect(screen.getByRole("button", { name: "Draw" })).toBeTruthy();
  }
  act(() => navigate("/settings"));
  await screen.findByRole("dialog", { name: "Your changes aren't saved" });
  press("Leave without them");
  await waitFor(() => expect(location.pathname).toBe("/settings"));
  vi.unstubAllGlobals();
});
