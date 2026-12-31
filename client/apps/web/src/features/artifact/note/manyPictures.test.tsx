// More pictures than a note can have, however they come: the first go in, the others are named, and the note is saved.
import { heardFeatures } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { forgottenMark, keepUnsentNote, unsentNotes } from "../../../app/keptNotes.ts";
import type { Services } from "../../../app/services.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import NotePage from "./NotePage.tsx";
import { sendUnsentNotes } from "./noteSending.ts";
import { SAVE_AFTER_MS } from "./noteSession.ts";
import { made, type FakeEditor } from "./test/fakeEditor.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const LIMIT = 20;
const BLOCK = {
  name: "week-card-1.block.html",
  type: "text/html",
  size: 128,
  sha256: "abc",
  block: { name: "week-card", version: 1, data: {} },
};
/** The server refuses a note with more files than the limit, as the real one does. */
function strictServer() {
  const entry = { kind: "block", name: "week-card", version: 1, source: "agent", group: "yours" };
  return noteServer(({ method, path, body }) => {
    const count = (body as { files?: unknown[] } | undefined)?.files?.length ?? 0;
    if (method === "POST" && path === "/api/v1/drafts" && count > LIMIT)
      return { status: 400, body: { error: { kind: "invalid", message: `at most ${LIMIT} files per artifact, got ${count}` } } };
    if (path === "/api/v1/catalog") return { body: { items: [entry], recent: [] } };
    if (path === "/api/v1/catalog/block/week-card") return { body: { entry, definition: { fields: [] } } };
    if (path === "/api/v1/blocks/week-card/fill") return { body: BLOCK };
    return undefined;
  });
}
let server = strictServer();
let uploaded: string[] = [];

const ref = (f: { name: string; type: string }) => ({ sha256: `sha-${f.name}`, size: 1, type: f.type, name: f.name });
const upload: Services["upload"] = async (files) => {
  uploaded.push(...files.map((f) => f.name));
  return files.map(ref);
};
const pictures = (count: number, from = 1) =>
  Array.from({ length: count }, (_, i) => new File(["x"], `p${from + i}.png`, { type: "image/png" }));
const names = (count: number, from = 1) => pictures(count, from).map((f) => f.name);

async function open(at: { draftId?: string; id?: string } = {}, over: Partial<Services> = {}) {
  const { services } = makeServices({}, { fetch: server.fetch });
  Object.assign(services, { upload, resolveFile: async (sha: string) => `blob:${sha}` }, over);
  heardFeatures(services.client, ["templates", "notes"]);
  const before = made.length;
  const view = renderWith(<NotePage {...at} />, services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  const editor = made.at(-1) as FakeEditor;
  await waitFor(() => expect(editor.box.closest("[hidden]")).toBeNull());
  return { editor, view, services };
}
const pause = () => act(() => vi.advanceTimersByTimeAsync(SAVE_AFTER_MS));
const placed = (editor: FakeEditor) => [...editor.box.value.matchAll(/\]\((.*?)\)/g)].map((m) => m[1]);
const saved = () =>
  server
    .saves()
    .at(-1)
    ?.files?.map((f) => f.name);

/** The ways files come into a note. */
const ways = {
  choosing: async (_: FakeEditor, files: File[]) =>
    void fireEvent.change(await screen.findByLabelText("Choose pictures"), { target: { files } }),
  paste: async ({ box }: FakeEditor, files: File[]) =>
    void fireEvent.paste(box, { clipboardData: { files, getData: () => "", types: ["Files"] } }),
  drop: async ({ box }: FakeEditor, files: File[]) => void fireEvent.drop(box, { dataTransfer: { files, types: ["Files"] } }),
};
type Way = keyof typeof ways;

beforeEach(() => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  localStorage.clear();
  server = strictServer();
  uploaded = [];
  history.replaceState(null, "", "/new");
});
afterEach(() => void vi.useRealTimers());

it.each([
  ["choosing", 19, ""],
  ["choosing", 20, ""],
  ["choosing", 21, "p21.png wasn't added: you can attach up to 20 files."],
  ["choosing", 45, "p21.png, p22.png, p23.png, p24.png, p25.png and 20 more weren't added: you can attach up to 20 files."],
  ["paste", 21, "p21.png wasn't added: you can attach up to 20 files."],
  ["drop", 21, "p21.png wasn't added: you can attach up to 20 files."],
] as [Way, number, string][])("%s %i pictures", async (way, count, says) => {
  const { editor } = await open();
  await act(async () => editor.type("Trip\nfirst words"));
  await act(() => ways[way](editor, pictures(count)));
  const most = Math.min(count, LIMIT);
  await waitFor(() => expect(placed(editor)).toEqual(names(most)));
  await pause();
  expect(saved()).toEqual(names(most));
  expect(uploaded).toEqual(names(most));
  expect(editor.box.value).toMatch(/^Trip\nfirst words\n/);
  expect(screen.queryByRole("alert")?.textContent ?? "").toBe(says);
  await waitFor(() => expect(screen.getByText("Saved")).toBeTruthy());
});

it("counts the pictures there: 15 and 10 new are 5 more, also when both go up at once", async () => {
  const waiting: (() => void)[] = [];
  const { editor } = await open({}, { upload: (files) => new Promise((done) => waiting.push(() => done(files.map(ref)))) });
  await act(() => ways.paste(editor, pictures(15)));
  await act(() => ways.paste(editor, pictures(10, 16)));
  await waitFor(() => expect(waiting).toHaveLength(2));
  for (const go of waiting) await act(async () => go());
  await waitFor(() => expect(placed(editor)).toEqual(names(20)));
  expect(screen.getByRole("alert").textContent).toMatch(/^p21\.png, p22\.png, p23\.png, p24\.png and p25\.png weren't added:/);
  await pause();
  expect(saved()).toEqual(names(20));
});

it("has room again for each picture whose place was deleted", async () => {
  const { editor } = await open();
  await act(() => ways.choosing(editor, pictures(20)));
  await waitFor(() => expect(placed(editor)).toHaveLength(20));
  await pause();
  await act(async () => editor.type(editor.box.value.replace("![Picture](p3.png)", "")));
  await act(() => ways.choosing(editor, pictures(2, 21)));
  await waitFor(() => expect(placed(editor)).toContain("p21.png"));
  expect(screen.getByRole("alert").textContent).toMatch(/^p22\.png wasn't added/);
  await pause();
  expect(saved()).toEqual(names(21).filter((n) => n !== "p3.png"));
});

it("says in the picker that a block has no room, and the note stays as it is", async () => {
  const { editor } = await open();
  await act(() => ways.choosing(editor, pictures(20)));
  await waitFor(() => expect(placed(editor)).toHaveLength(20));
  const before = editor.box.value;
  fireEvent.click(await screen.findByRole("button", { name: "Add a block" }, { timeout: 1600 }));
  fireEvent.click(await screen.findByText("Week card"));
  fireEvent.click(await screen.findByText("Insert block"));
  expect(await screen.findByText(`${BLOCK.name} wasn't added: you can attach up to 20 files.`)).toBeTruthy();
  expect(editor.box.value).toBe(before);
});

it("a note kept with 23 pictures waits until it is opened, and is then saved with every word", async () => {
  const text = {
    title: "Trip",
    body: `before\n${names(23)
      .map((n) => `![Picture](${n})`)
      .join("\n")}\nafter`,
    files: pictures(23).map(ref),
  };
  const newId = `d_${"a".repeat(26)}`;
  const empty = { title: "", body: "", files: [] };
  const kept = { text, state: { newId, revision: 0, baseVersion: 0, base: empty, unanswered: text } };
  keepUnsentNote("stuck", { scope: "home", note: `d:${newId}`, kept, at: Date.now() }, forgottenMark("home"));
  // Nobody would see what was left out: sending in the background leaves it as it is.
  const { services } = makeServices({}, { fetch: server.fetch });
  expect(await sendUnsentNotes(services.client, "home")).toBe(1);
  expect(unsentNotes("home")).toHaveLength(1);
  expect(server.drafts.size).toBe(0);

  const { editor } = await open();
  await waitFor(() => expect(server.drafts.size).toBe(1));
  const [draft] = [...server.drafts.values()];
  expect(draft).toMatchObject({ title: "Trip", body: text.body });
  expect(draft?.files.map((f) => f.name)).toEqual(names(20));
  expect(editor.box.value).toBe(`Trip\n${text.body}`);
  expect(await screen.findByText("p21.png, p22.png and p23.png weren't added: you can attach up to 20 files.")).toBeTruthy();
  await waitFor(() => expect(screen.getByText("Saved")).toBeTruthy());
  expect(unsentNotes("home")).toEqual([]);
});

it.each([true, false])("keeps the other device's pictures and reports omissions (same name: %s)", async (same) => {
  server.note("t1", "start\nend");
  const { editor } = await open({ id: "t1" });
  const name = same ? "p1.png" : "remote.png";
  server.personPost("t1", `their start\nend\n![remote](${name})`);
  const remote = pictures(14, 11).map(ref);
  remote.unshift({ ...remote[0]!, name, sha256: "remote" });
  server.notes.get("t1")!.versions[1]!.files = remote;
  await act(async () => editor.type(`T\n${same ? "start" : "mine"}\nend`));
  await act(() => ways.choosing(editor, pictures(10)));
  await waitFor(() => expect(placed(editor)).toHaveLength(10));
  await pause();
  const savedNote = server.saves().at(-1)!;
  expect(savedNote.files).toHaveLength(20);
  expect(savedNote.files).toEqual(expect.arrayContaining(remote));
  if (same) {
    expect(savedNote.files).toContainEqual(expect.objectContaining({ name: "p1-2.png", sha256: "sha-p1.png" }));
    expect(savedNote.body).toContain("![remote](p1.png)");
    expect(savedNote.body).toContain("](p1-2.png)");
  }
  expect(screen.getByText(/p6.png, p7.png, p8.png, p9.png and p10.png weren't added/)).toBeTruthy();
  if (!same) {
    expect(screen.getByText(/Also changed on another device/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Show version 2" }));
    expect(await screen.findByText(/their start/)).toBeTruthy();
  }
});

it.each([
  { deleted: ["p1.png"], left: ["p1-2.png"] },
  { deleted: ["p1-2.png"], left: ["p1.png"] },
  { deleted: ["p1.png", "p1-2.png"], left: [] },
])("of two pictures with the same contents, only that whose place was deleted goes: $deleted", async ({ deleted, left }) => {
  const same = async (files: { name: string; type: string }[]) => files.map((f) => ({ ...ref(f), sha256: "same" }));
  const { editor, view } = await open({}, { upload: same as Services["upload"] });
  await act(() => ways.choosing(editor, [...pictures(1), ...pictures(1)]));
  await waitFor(() => expect(placed(editor)).toEqual(["p1.png", "p1-2.png"]));
  await pause();
  expect(saved()).toEqual(["p1.png", "p1-2.png"]);
  const text = deleted.reduce((now, name) => now.replace(`![Picture](${name})`, "gone"), editor.box.value);
  await act(async () => editor.type(text));
  await pause();
  expect(saved()).toEqual(left);
  view.unmount();
  const again = await open({ draftId: [...server.drafts.keys()][0]! });
  expect(again.editor.box.value).toBe(text);
  expect([...server.drafts.values()][0]?.files.map((f) => f.name)).toEqual(left);
});
