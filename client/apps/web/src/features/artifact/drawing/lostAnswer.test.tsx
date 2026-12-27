// A save that was stored but not answered, and what happened elsewhere before this browser came back.
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeAll, beforeEach, expect, it, vi } from "vitest";
import type { FileRef } from "@cadenza/app-transport/api";
import { KeyProvider } from "../../../app/keys.tsx";
import { navigate } from "../../../app/router.tsx";
import { fullStorage, libItem, libPage, makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { words } from "../../../app/unsentStore.ts";
import { lostHere } from "../../../app/useAskSignOut.tsx";
import { loadLate } from "../../library/lazy.tsx";
import LibraryPage from "../../library/LibraryPage.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { access, ownView } from "../test/setup.tsx";
import { UploadHost } from "../upload/UploadHost.tsx";
import { EditorWindow } from "./EditorWindow.tsx";
// Loaded with the file: their first load is not what a test here waits for.
import "./DrawingEditor.tsx";
import "./KeptDrawing.tsx";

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
async function backAfterTheirs() {
  const { versions, open } = server(["old"]);
  const before = open();
  showPage(before.services);
  await edit();
  draw("old", "a");
  press("Save");
  await screen.findByText("Offline · kept on this device");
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
  return versions;
}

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

it("lists a new drawing whose first save was not answered, counts it at sign-out, and saves it as one drawing", async () => {
  const { versions, open } = server([]);
  const before = open();
  renderWith(<EditorWindow start={{ title: "", resolve: async () => "" }} close={() => {}} />, before.services);
  await screen.findByRole("button", { name: "Draw" });
  fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Train map" } });
  draw("a");
  press("Save");
  await screen.findByText("Offline · kept on this device");
  fireEvent.change(screen.getByLabelText("Title"), { target: { value: "Tram map" } });
  draw("a", "b");
  cleanup();

  const { services, f } = open();
  renderWith(
    <KeyProvider>
      <LibraryPage />
      <UploadHost />
    </KeyProvider>,
    services,
  );
  const row = await screen.findByRole("button", { name: "Tram map, not saved" });
  expect(lostHere("Signing out")).toContain("1 drawing");
  fireEvent.click(row);
  expect((await screen.findByRole("button", { name: "Draw" })).dataset.shapes).toBe("a,b");
  press("Save them");
  await screen.findByText("Saved · version 2");
  const [lost] = before.f.of("POST", "/api/v1/artifacts/drawings");
  expect(f.of("POST", "/api/v1/artifacts/drawings").map((r) => r.body)).toEqual([lost?.body]);
  expect(versions).toEqual(["a", "a,b"]);
  expect(screen.queryByRole("button", { name: "Tram map, not saved", hidden: true })).toBeNull();
  expect(await screen.findByRole("link", { name: /^Tram map/, hidden: true })).toBeTruthy();
  expect(lostHere("Signing out")).toBe("");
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
