// A drawing kept on this device meets the repair of shapes the board can't read. The server knows a save by its bytes.
import { beforeEach, expect, it, vi } from "vitest";
import type { FileRef } from "@cadenza/app-transport/api";
import { makeServices } from "../../../app/test/helpers.tsx";
import type { Scene } from "./scene.ts";
import { Session, type Start } from "./session.ts";
import { device, type Draft } from "./unsavedDrawings.ts";

type Raw = Record<string, unknown>;
beforeEach(() => localStorage.clear());
vi.mock("./loadDrawing.ts", () => ({
  loadDrawing: async () => ({
    // Like the editor's own: a line without points stops it.
    pictures: async ({ elements }: { elements: Raw[] }) => {
      if (elements.some((e) => e.type === "line" && !e.points)) throw Error("no picture");
      return { png: async () => new Blob(["png"]), upload: async () => ({ box: [0, 0, 12, 12] }) };
    },
  }),
}));

/** Shapes as the board gives them. */
const drawn = (id: string, index: string): Raw => ({
  id,
  type: "rectangle",
  x: 1,
  y: 2,
  width: 90,
  height: 60,
  angle: 0,
  groupIds: [],
  frameId: null,
  index,
  boundElements: null,
  link: null,
  locked: false,
});
const sceneOf = (...elements: Raw[]) => ({ elements, files: {} }) as unknown as Scene;
const broken: Raw = { id: "l1", type: "line", width: 160, height: 80 };
const mended = [
  [0, 0],
  [160, 80],
];

/** Drawing t1 and note n1 by the server's rules: what the latest version holds is that version, whatever it was based on. */
function server(lose = false) {
  const versions = ["first"];
  const sent: Raw[][] = [];
  const save = ({ body }: { body?: unknown }) => {
    const { file, files, base_version } = body as { file?: FileRef; files?: FileRef[]; base_version: number };
    const text = (file ?? files![0]!).sha256;
    if (text !== versions.at(-1)) {
      if (base_version !== versions.length)
        return { status: 409, body: { error: { kind: "conflict", reason: "stale", message: "changed" } } };
      versions.push(text);
      sent.push((JSON.parse(text) as { elements: Raw[] }).elements);
    }
    const status = lose ? 503 : 200;
    lose = false;
    return { status, body: { artifact_id: "t1", version: versions.length } };
  };
  const open = async (more: Partial<Start> = {}) => {
    const { services, f } = makeServices({
      "POST /api/v1/artifacts/t1/drawing": save,
      "GET /api/v1/artifacts/t1/note": () => ({
        body: { version: versions.length, body: "Map", files: [{ name: "map.excalidraw", type: "x", size: 1, sha256: versions.at(-1) }] },
      }),
      "POST /api/v1/artifacts/t1/note": save,
      "GET /api/v1/threads/t1": () => ({ body: { posts: versions.map((_, i) => ({ id: `p${i}`, seq: i + 1 })) } }),
    });
    // A file is named by all that is in it.
    services.upload = async (files) =>
      Promise.all(files.map(async (file) => ({ name: file.name, type: file.type, size: file.size, sha256: await file.text() })));
    const session = new Session(services, { id: "t1", version: versions.length, title: "Map", resolve: async () => "", ...more }, () => {});
    await session.open();
    return { session, f };
  };
  return { versions, sent, open };
}
const keep = (draft: Partial<Draft>) =>
  device("home", "t1").keep({ id: "t1", title: "Map", version: 1, retry: "r2", scene: sceneOf(), ...draft });

it.each([undefined, "map.excalidraw"])("sends an unanswered save again byte for byte after a reload (in a note: %s)", async (inline) => {
  const { versions, open } = server(true);
  const { session: before } = await open({ inline });
  before.change(sceneOf(drawn("a", "a0"), drawn("b", "a1")));
  expect(await before.save()).toBe(false);
  before.stop();
  expect(versions).toHaveLength(2);

  const { session } = await open({ inline, version: 1 });
  const saved = await session.save();
  expect(session.conflict, "a conflict with itself").toBeUndefined();
  expect(saved).toBe(true);
  expect(session.draft.version).toBe(2);
  expect(versions).toHaveLength(2);
});

it("repairs a kept drawing and retries the repaired content after a lost answer", async () => {
  keep({ scene: sceneOf(drawn("a", "a0"), broken) });
  const { sent, open } = server(true);
  const { session } = await open();
  expect(session.draft.scene.elements[1]).toMatchObject({ points: mended });
  expect(await session.save()).toBe(false);
  session.stop();
  const { session: resumed } = await open({ version: 1 });
  expect(await resumed.save()).toBe(true);
  expect(resumed.draft.version).toBe(2);
  expect(sent).toHaveLength(1);
  expect(sent[0]).toMatchObject([{ id: "a" }, { id: "l1", points: mended }]);
});

it("repairs what was sent without an answer too, then sends the newer strokes", async () => {
  const old = { id: "t1", title: "Map", version: 1, retry: "r1", scene: sceneOf(broken) };
  keep({ scene: sceneOf(broken, drawn("b", "a1")), sent: old });
  const { sent, open } = server();
  const { session } = await open();
  expect(await session.save(), session.error).toBe(true);
  expect(sent.map((s) => s.map((e) => e.id))).toEqual([["l1"], ["l1", "b"]]);
  expect(sent[0]).toMatchObject([{ points: mended }]);
});

it("makes no version of a repair alone", async () => {
  const { versions, open } = server();
  const file = new File([JSON.stringify({ type: "excalidraw", elements: [broken] })], "map.excalidraw");
  const { session, f } = await open({ file });
  expect(session.draft.scene.elements[0]).toMatchObject({ points: mended });
  expect(await session.save()).toBe(true);
  expect(f.of("POST", "/api/v1/artifacts/t1/drawing")).toHaveLength(0);
  expect(versions).toHaveLength(1);
});
