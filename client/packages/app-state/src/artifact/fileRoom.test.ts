// More files than a note can have: the first go in, the others are named, and the note is saved all the same.
import type { FileRef } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { note, world } from "../test/noteWorld.ts";
import type { DraftText } from "./draftTexts.ts";
import { fitted, roomFor } from "./fileRoom.ts";
import { MAX_FILES } from "./keptFiles.ts";
import { NoteHold } from "./noteHold.ts";

const file = (name: string, type = "image/webp"): FileRef => ({ name, sha256: `sha-${name}`, type, size: 1 });
const files = (from: number, to: number) => Array.from({ length: to - from + 1 }, (_, i) => file(`${from + i}.webp`));
const names = (of: readonly { name: string }[]) => of.map((f) => f.name);
const drawing = (sha: string) => [
  { ...file(`${sha}.excalidraw`, "application/octet-stream"), sha256: sha },
  file(`drawing-${sha}.png`, "image/png"),
];

describe("the room a note has left", () => {
  it.each([
    [0, 19, 19, ""],
    [0, 20, 20, ""],
    [0, 21, 20, "21.webp wasn't added: you can attach up to 20 files."],
    [0, 22, 20, "21.webp and 22.webp weren't added: you can attach up to 20 files."],
    [0, 45, 20, "21.webp, 22.webp, 23.webp, 24.webp, 25.webp and 20 more weren't added: you can attach up to 20 files."],
    [15, 10, 5, "6.webp, 7.webp, 8.webp, 9.webp and 10.webp weren't added: you can attach up to 20 files."],
    [20, 1, 0, "1.webp wasn't added: you can attach up to 20 files."],
    [23, 1, 0, "1.webp wasn't added: you can attach up to 20 files."],
  ])("with %i there and %i new takes %i", (there, picked, takes, over) => {
    const room = roomFor(there, files(1, picked));
    expect(names(room.fit)).toEqual(names(files(1, takes)));
    expect(room.over).toBe(over);
  });

  it("counts a drawing with its picture", () => {
    const room = roomFor(19, [file("a.excalidraw"), file("b.webp")], (f) => (f.name === "a.excalidraw" ? 2 : 1));
    expect(names(room.fit)).toEqual(["b.webp"]);
    expect(room.over).toMatch(/^a\.excalidraw wasn't added/);
  });
});

describe("a text with too many files", () => {
  const over = (of: FileRef[], onServer: FileRef[] = []) => fitted({ text: { ...note("words"), files: of } }, onServer);

  it("stays as it is when they fit", () => {
    const full = { text: { ...note("words"), files: files(1, 20) } };
    expect(fitted(full, [])).toBe(full);
  });
  it("keeps what the server has, wherever it stands", () => {
    const { text, strip } = over([...files(1, 10), ...files(11, 25)], files(11, 25));
    expect(names(text.files)).toEqual([...names(files(1, 5)), ...names(files(11, 25))]);
    expect(strip?.text).toMatch(/^6\.webp, 7\.webp, 8\.webp, 9\.webp and 10\.webp weren't added/);
  });
  it("never leaves a drawing without its picture, or the picture without its drawing", () => {
    const [scene, picture] = drawing("abc") as [FileRef, FileRef];
    const cut = over([...files(1, 19), scene, picture]);
    expect(names(cut.text.files)).toEqual(names(files(1, 19)));
    expect(cut.strip?.text).toBe("abc.excalidraw wasn't added: you can attach up to 20 files.");
    expect(names(over([picture, ...files(1, 18), scene, file("last.webp")]).text.files)).toEqual([
      picture.name,
      ...names(files(1, 18)),
      scene.name,
    ]);
  });
});

/** The server as it is: it refuses a text with more files than the limit. */
function limited() {
  const w = world();
  const { fetch } = w.server;
  const client = { ...w.client };
  client.call = (async (...args: Parameters<typeof w.client.call>) => {
    const sent = (args[1] as { body?: { files?: unknown[] } } | undefined)?.body?.files?.length ?? 0;
    if (sent > MAX_FILES) throw Object.assign(new Error(`at most 20 files per artifact, got ${sent}`), { status: 400, kind: "invalid" });
    return w.client.call(...args);
  }) as typeof w.client.call;
  return { ...w, fetch, client };
}
const body = Array.from({ length: 23 }, (_, i) => `![Picture](${i + 1}.webp)`).join("\n");
const stuck: DraftText = { title: "Trip", body: `before\n${body}\nafter`, files: files(1, 23) };

describe("a note kept with too many files", () => {
  it("is saved when it is opened: every word stays, and the strip names the files left out", async () => {
    const { client, server } = limited();
    const hold = NoteHold.from(client, new NoteHold(client).snapshot(stuck));
    const out = await hold.save(stuck);
    expect(server.saves()).toHaveLength(1);
    expect(server.saves()[0]).toMatchObject({ title: "Trip", body: stuck.body, files: files(1, 20) });
    expect(out.strip).toEqual({ text: "21.webp, 22.webp and 23.webp weren't added: you can attach up to 20 files." });
    // The editor then has the same files, and the next save says nothing any more.
    let shown = stuck;
    await hold.show({ text: () => shown, apply: async (next) => ((shown = next), true) });
    expect(shown).toEqual({ ...stuck, files: files(1, 20) });
    expect((await hold.save({ ...shown, body: `${shown.body}\nmore` })).strip).toBeUndefined();
  });

  it("waits, with all its files, while nobody looks at it", async () => {
    const { client, server } = limited();
    const hold = new NoteHold(client);
    hold.unseen = true;
    await expect(hold.save(stuck)).rejects.toThrow("got 23");
    expect(server.saves()).toEqual([]);
    expect(hold.snapshot(stuck).unanswered?.files).toHaveLength(23);
  });

  it("is saved when two devices added more together than fit: what the server has stays", async () => {
    const { client, server } = limited();
    server.note("t_1", "one");
    const [here, there] = [new NoteHold(client, { artifactId: "t_1" }), new NoteHold(client, { artifactId: "t_1" })];
    await here.open();
    await there.open();
    await there.save({ ...note("one"), files: files(1, 15) });
    const out = await here.save({ ...note("one\ntwo"), files: files(16, 25) });
    const [draft] = [...server.drafts.values()];
    expect(draft?.body).toBe("one\ntwo");
    expect(draft?.files.map((f) => f.name).sort()).toEqual(names(files(1, 20)).sort());
    expect(out.strip?.text).toMatch(/^21\.webp, 22\.webp, 23\.webp, 24\.webp and 25\.webp weren't added/);
  });
});
