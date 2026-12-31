// More pictures than a note can have, on the phone: the first go in, the others are named, and the note is saved.
import { afterEach, beforeEach, expect, it, jest } from "@jest/globals";
import { act, screen, waitFor } from "@testing-library/react-native";
import { NoteHold } from "@cadenza/app-state";
import { uploadFiles, type UploadItem } from "@cadenza/app-transport";
import type { NoteRecord } from "../../lib/notes/store";
import { SHOW_AGAIN_MS } from "../../lib/notes/timing";
import { pickFiles, readFiles } from "../../native/files";
import { noteMocks } from "../../test/noteMocks";
import { notePage } from "../../test/notePage";
import { HOME, source } from "../../test/noteSource";
import { show, status, type } from "../../test/noteScreen";
import { tap } from "../../test/tap";
import { sendWaiting } from "../../lib/notes/outbox";
import { notes } from "./notes";
import { sourceAway, sourceLink } from "./sourceLink";

jest.mock("@cadenza/app-transport", () => ({
  ...jest.requireActual<typeof import("@cadenza/app-transport")>("@cadenza/app-transport"),
  uploadFiles: jest.fn(),
}));

type Mocks = typeof import("../../test/noteMocks");
jest.mock("react-native-webview", () => jest.requireActual<typeof import("../../test/notePage")>("../../test/notePage").noteWebView);
jest.mock("./notes", () => jest.requireActual<Mocks>("../../test/noteMocks").notesModule);
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);
jest.mock("../../native/fontFiles", () => ({ fontFiles: async () => [] }));
jest.mock("../../native/editorPage", () => ({ editorPage: async () => "<html></html>" }));
jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

const LIMIT = 20;
const names = (count: number, from = 1) => Array.from({ length: count }, (_, i) => `p${from + i}.png`);
const ref = ({ name, type }: { name: string; type: string }) => ({ name, type, size: 10, sha256: `sha-${name}` });
const refs = (count: number) => names(count).map((name) => ref({ name, type: "image/png" }));

/** A source that refuses a note with more files than the limit, as the server does. */
function strict() {
  const s = source();
  const { call } = s.client;
  s.client.call = (async (...args: Parameters<typeof call>) => {
    const count = (args[1] as { body?: { files?: unknown[] } } | undefined)?.body?.files?.length ?? 0;
    s.says.refuses = count > LIMIT ? `at most ${LIMIT} files per artifact, got ${count}` : "";
    return call(...args);
  }) as typeof call;
  return s;
}

/** The person picks these files with Attach. */
async function pick(files: string[]) {
  const items = files.map((name) => ({ name, type: "image/png", data: { size: 10 } as Blob }));
  jest.mocked(pickFiles).mockResolvedValue([]);
  jest.mocked(readFiles).mockResolvedValue(items);
  await tap(screen.getByTestId("note-attach"));
  await act(async () => jest.advanceTimersByTimeAsync(2000));
}
const placed = () => notePage.got.flatMap((m) => (m.type === "picture" ? [m.name] : []));

beforeEach(() => {
  jest.useFakeTimers();
  notePage.reset();
  noteMocks.reset();
  jest.mocked(uploadFiles).mockReset();
  jest.mocked(uploadFiles).mockImplementation(async (_, items) => (items as UploadItem[]).map(ref));
});
afterEach(() => void jest.useRealTimers());

it.each([
  { how: "together", batches: [["trip.png", "trip.png"]], expected: ["trip.png", "trip-2.png"] },
  { how: "one at a time", batches: [["trip.png"], ["trip.png"]], expected: ["trip.png", "trip-2.png"] },
  { how: "with both names taken", batches: [["trip.png", "trip-2.png"], ["trip.png"]], expected: ["trip.png", "trip-2.png", "trip-3.png"] },
])("keeps different pictures named alike in order when added $how", async ({ batches, expected }) => {
  const s = strict();
  let next = 0;
  jest
    .mocked(uploadFiles)
    .mockImplementation(async (_, items) => (items as UploadItem[]).map((item) => ({ ...ref(item), sha256: `picture-${++next}` })));
  const view = await show({ place: HOME.id }, s.place);
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  await type("Trip\nfirst words");
  const markdown = (name: string) => `\n![Picture](${name})\n`;
  for (const batch of batches) {
    const before = placed().length;
    await pick(batch);
    // The editor page writes the names it received into the note.
    await type(notePage.text + placed().slice(before).map(markdown).join(""));
  }
  await waitFor(() => expect(status()).toBe("Saved"));
  const saved = s.server.saves().at(-1);
  expect(saved?.files).toMatchObject(expected.map((name, i) => ({ name, sha256: `picture-${i + 1}` })));
  const body = "first words" + expected.map(markdown).join("");
  expect(saved?.body).toBe(body);
  const [record] = await notes.of(HOME.id).list();
  await view.unmount();
  notePage.reset();
  await show({ place: HOME.id, noteKey: record!.key }, s.place);
  await waitFor(() => expect(notePage.text).toBe(`Trip\n${body}`));
});

it.each([
  [19, ""],
  [20, ""],
  [21, "p21.png wasn't added: you can attach up to 20 files."],
  [45, "p21.png, p22.png, p23.png, p24.png, p25.png and 20 more weren't added: you can attach up to 20 files."],
])("%i pictures", async (count, says) => {
  const s = strict();
  await show({ place: HOME.id }, s.place);
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  await type("Trip\nfirst words");
  await pick(names(count));
  const fit = names(Math.min(count, LIMIT));
  expect(placed()).toEqual(fit);
  await waitFor(() => expect(status()).toBe("Saved"));
  expect(s.server.saves().at(-1)).toMatchObject({ title: "Trip", body: "first words" });
  expect(
    s.server
      .saves()
      .at(-1)
      ?.files?.map((f) => f.name),
  ).toEqual(fit);
  if (says) expect(screen.getByTestId("note-error")).toHaveTextContent(says);
  else expect(screen.queryByTestId("note-error")).toBeNull();
});

it("counts the pictures there: 15 and 10 new are 5 more", async () => {
  const s = strict();
  await show({ place: HOME.id }, s.place);
  await waitFor(() => expect(notePage.got.some((m) => m.type === "open")).toBe(true));
  await type("Trip\nfirst words");
  await pick(names(15));
  expect(screen.queryByTestId("note-error")).toBeNull();
  await pick(names(10, 16));
  expect(placed()).toEqual(names(20));
  expect(screen.getByTestId("note-error")).toHaveTextContent(
    "p21.png, p22.png, p23.png, p24.png and p25.png weren't added: you can attach up to 20 files.",
  );
  await waitFor(() => expect(status()).toBe("Saved"));
  expect(
    s.server
      .saves()
      .at(-1)
      ?.files?.map((f) => f.name),
  ).toEqual(names(20));
});

it("a note kept with 23 pictures waits until it is opened, and is then saved with every word", async () => {
  const s = strict();
  const body = `before\n${names(23)
    .map((n) => `![${n}](${n})`)
    .join("\n")}\nafter`;
  const text = { title: "Trip", body, files: refs(23) };
  const store = notes.of(HOME.id);
  const state = new NoteHold(s.client).snapshot(text);
  const record = { key: "n1", text, state, unsent: true, createdAt: 1, updatedAt: 1 } as unknown as NoteRecord;
  await store.write(store.claim("n1"), () => record);
  // Nobody would see what was left out: the outbox leaves it as it is.
  const link = (r: NoteRecord) => sourceLink({ id: HOME.id, name: "Home", client: s.client }, { state: r.state }, () => true, true);
  expect(await sendWaiting(store, { open: () => false, link, away: sourceAway })).toBe(0);
  expect((await store.get("n1"))?.text.files).toHaveLength(23);
  expect(s.server.drafts.size).toBe(0);

  await show({ place: HOME.id, noteKey: "n1" }, s.place);
  // The editor may open after the answer: what the note has is offered to it again.
  await act(async () => jest.advanceTimersByTimeAsync(SHOW_AGAIN_MS));
  await waitFor(() => expect(status()).toBe("Saved"));
  const [draft] = [...s.server.drafts.values()];
  expect(draft).toMatchObject({ title: "Trip", body });
  expect(draft?.files.map((f) => f.name)).toEqual(names(20));
  expect(notePage.text).toBe(`Trip\n${body}`);
  expect(screen.getByTestId("note-strip")).toHaveTextContent(
    /^p21\.png, p22\.png and p23\.png weren't added: you can attach up to 20 files\./,
  );
  expect((await store.get("n1"))?.unsent).toBe(false);
});

it.each([true, false])("keeps the other device's pictures and reports omissions (same name: %s)", async (same) => {
  const s = strict();
  const { server } = s;
  server.note("t1", "start\nend");
  const hold = new NoteHold(s.client, { artifactId: "t1" });
  await hold.open();
  const files = ["p1.png", ...names(9, 16)].map((name) => ref({ name, type: "image/png" }));
  const text = { title: "T", body: `${same ? "start" : "mine"}\nend\n![local](p1.png)`, files };
  const store = notes.of(HOME.id);
  const record = { key: "n1", text, state: hold.snapshot(text), unsent: true, createdAt: 1, updatedAt: 1 } as unknown as NoteRecord;
  await store.write(store.claim("n1"), () => record);
  const name = same ? "p1.png" : "remote.png";
  server.personPost("t1", `their start\nend\n![remote](${name})`);
  const remote = refs(15).slice(1);
  remote.unshift({ ...remote[0]!, name, sha256: "remote" });
  server.notes.get("t1")!.versions[1]!.files = remote;
  const view = await show({ place: HOME.id, noteKey: "n1" }, s.place);
  await act(async () => jest.advanceTimersByTimeAsync(SHOW_AGAIN_MS));
  await waitFor(() => expect(status()).toBe("Saved"));
  const savedNote = server.saves().at(-1)!;
  expect(savedNote.files).toHaveLength(20);
  expect(savedNote.files).toEqual(expect.arrayContaining(remote));
  if (same) {
    expect(savedNote.files).toContainEqual(expect.objectContaining({ name: "p1-2.png", sha256: "sha-p1.png" }));
    expect(savedNote.body).toContain("![remote](p1.png)");
    expect(savedNote.body).toContain("](p1-2.png)");
  }
  expect(screen.getByTestId("note-strip")).toHaveTextContent(/p20\.png, p21\.png, p22\.png, p23\.png and p24\.png weren't added/);
  if (!same) {
    expect(screen.getByTestId("note-strip")).toHaveTextContent(/Also changed on another device\./);
    await tap(screen.getByText("Show version 2"));
    expect(view.shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "artifact", source: HOME.id, id: "t1", version: 2 } });
  }
});
