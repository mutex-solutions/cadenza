// One device changes a picture, a drawing or a file of the note, the other takes it out: the change stays in the note
// where it was, whoever saves first, and the device that comes back hears of it.
import type { FileRef } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { CODEX } from "../test/noteServer.ts";
import { note, twoDevices } from "../test/noteWorld.ts";
import type { DraftText } from "./draftTexts.ts";
import { NoteHold } from "./noteHold.ts";

const STRIP = { text: "Also changed on another device.", action: "Show version 2", version: 2 };
const WITHOUT = "alpha\n\ndelta";
const ref = (sha256: string, name: string, type: string): FileRef => ({ name, sha256, size: 1, type });

const KINDS: [string, string, (sha: string) => FileRef[]][] = [
  ["a picture", "![Picture](photo.webp)", (sha) => [ref(sha, "photo.webp", "image/webp")]],
  [
    "a drawing",
    "![Map](map.excalidraw)",
    (sha) => [ref(sha, "map.excalidraw", "application/json"), ref(`png-${sha}`, `drawing-${sha}.png`, "image/png")],
  ],
  ["a file", "[Plan](plan.pdf)", (sha) => [ref(sha, "plan.pdf", "application/pdf")]],
];

const noteWith = (line: string, files: (sha: string) => FileRef[]) => {
  const body = `alpha\n\n${line}\n\ndelta`;
  const made = (sha: string, text = body): DraftText => ({ ...note(text), files: files(sha) });
  // The web lets go of a file whose line is deleted; the phone has it until it is removed from the list.
  const ways: [string, DraftText][] = [
    ["web", note(WITHOUT)],
    ["phone", made("old", WITHOUT)],
  ];
  return { BODY: body, made, ways };
};

describe.each(KINDS)("%s changed on one device and taken out on the other", (_, line, files) => {
  const { BODY, made, ways } = noteWith(line, files);

  describe.each(ways)("as the %s takes it out", (_, gone) => {
    for (const kept of [true, false])
      for (const how of ["the same editor", "one that goes on from what was stored"]) {
        const when = `${kept ? "kept before" : "kept by this save"}, ${how}`;
        const back = (client: ConstructorParameters<typeof NoteHold>[0], a: NoteHold, mine: DraftText) =>
          how === "the same editor" ? a : NoteHold.from(client, JSON.parse(JSON.stringify(a.snapshot(mine))));

        it(`the change was saved first: ${when}`, async () => {
          const { client, server, a, b, lost, versions } = await twoDevices(made("old"));
          await lost(gone);
          await b.save(made("b"));
          if (kept) await b.keep();
          const { text, strip } = await back(client, a, gone).save(gone);
          expect(text.body).toBe(BODY);
          expect(text.files).toEqual(files("b"));
          expect(server.text("t_1")).toBe(BODY);
          expect(strip).toEqual(STRIP);
          expect(versions[1]?.files).toEqual(files("b"));
          // Nothing of the other device's left its page.
          expect((await b.refresh(made("b"))).strip).toBeUndefined();
        });

        it(`it was taken out first: ${when}`, async () => {
          const { client, server, a, b, lost } = await twoDevices(made("old"));
          await lost(made("a"));
          await b.save(gone);
          if (kept) await b.keep();
          const { text, strip } = await back(client, a, made("a")).save(made("a"));
          expect(text.body).toBe(BODY);
          expect(text.files).toEqual(files("a"));
          expect(server.text("t_1")).toBe(BODY);
          expect(strip).toEqual(STRIP);
          const there = await b.refresh(gone);
          expect(there.text.body).toBe(BODY);
          expect(there.text.files).toEqual(files("a"));
        });
      }
  });
});

describe.each(KINDS)("%s on two devices", (_, line, files) => {
  const { BODY, made, ways } = noteWith(line, files);

  describe.each(ways)("as the %s takes it out", (_, gone) => {
    it("stays when the other device had changed it too before it took it out", async () => {
      const { a, b } = await twoDevices(made("old"));
      await b.save(gone.files.length ? made("b", WITHOUT) : gone);
      const { text, strip } = await a.save(made("a"));
      expect(text.body).toBe(BODY);
      expect(text.files[0]).toEqual(files("a")[0]);
      expect(strip).toEqual(STRIP);
    });

    it("goes when both took it out, whatever one of them had changed before", async () => {
      const { a, b } = await twoDevices(made("old"));
      await b.save(made("b", WITHOUT));
      const { text, strip } = await a.save(gone);
      expect(text.body).toBe(WITHOUT);
      expect(strip).toBeUndefined();
    });

    it("goes as always when nobody changed it, and nothing is said", async () => {
      const { a, b } = await twoDevices(made("old"));
      await b.save(made("old", `${BODY}\nfrom b`));
      const { text, strip } = await a.save(gone);
      expect(text.body).toBe(`${WITHOUT}\nfrom b`);
      expect(strip).toBeUndefined();
      expect((await b.refresh(made("old", `${BODY}\nfrom b`))).strip).toBeUndefined();
    });

    it("goes when it was changed here before and the other device has seen that", async () => {
      const { a, b, server } = await twoDevices(made("old"));
      await a.save(made("a"));
      await a.keep();
      const { text: seen } = await b.refresh(made("old"));
      expect(seen.files).toEqual(files("a"));
      b.shown();
      await b.save(gone.files.length ? made("a", WITHOUT) : gone);
      const { text, strip } = await a.refresh(made("a"));
      expect(text.body).toBe(WITHOUT);
      expect(strip).toBeUndefined();
      expect(server.text("t_1")).toBe(WITHOUT);
    });
  });
});

describe.each(KINDS)("%s that was changed, and taken out here", (_, line, files) => {
  const { BODY, made } = noteWith(line, files);

  it("is said also when it was only removed from the list of files", async () => {
    const { a, b } = await twoDevices(made("old"));
    await b.save(made("b"));
    const { text, strip } = await a.save(note(BODY));
    expect(text).toEqual(made("b"));
    expect(strip).toEqual(STRIP);
  });

  it("comes back in its place, and the other words deleted with it don't", async () => {
    const long = `alpha\n\nold words\n\n${line}\n\nmore\n\ndelta`;
    const { a, b } = await twoDevices(made("old", long));
    await b.save(made("b", long));
    const { text, strip } = await a.save(note("alpha\n\nnew words\n\ndelta"));
    expect(text.body).toBe(`alpha\n\nnew words\n\n${line}\n\ndelta`);
    expect(strip).toEqual(STRIP);
  });

  it("says who changed it, and not that what was taken out here stayed out", async () => {
    const { server, a, versions } = await twoDevices(made("old"));
    server.agentPost("t_1", BODY);
    versions.at(-1)!.files = files("b");
    const { text, strip } = await a.save(note(WITHOUT));
    expect(text.body).toBe(BODY);
    expect(strip).toEqual({ text: "Codex on vm-03 changed lines you were writing.", action: "Show version 2", version: 2 });
  });

  it("says who changed it also when it is taken out here before an agent's change shows", async () => {
    const { server, a, versions } = await twoDevices(made("old"));
    server.agentPost("t_1", BODY);
    versions.at(-1)!.files = files("b");
    await a.refresh(made("old"));
    let mine = note(WITHOUT);
    const { strip } = await a.show({ text: () => mine, apply: async (next) => ((mine = next as typeof mine), true) });
    expect(mine.body).toBe(BODY);
    expect(strip).toEqual({ text: "Codex on vm-03 changed lines you were writing.", action: "Show version 2", version: 2 });
  });

  it("is said also when it is taken out here before the change shows", async () => {
    const { a, b } = await twoDevices(made("old"));
    await b.save(made("b"));
    await b.keep();
    await a.refresh(made("old"));
    let mine = note(WITHOUT);
    const { strip } = await a.show({ text: () => mine, apply: async (next) => ((mine = next as typeof mine), true) });
    expect(mine.body).toBe(BODY);
    expect(strip).toEqual(STRIP);
  });
});

describe.each(KINDS)("%s taken out here after it was changed", (_, line, files) => {
  const { BODY, made } = noteWith(line, files);

  it("stays out when it was changed here too before that, and the other's version is named", async () => {
    const { a, b } = await twoDevices(made("old"));
    await b.save(made("b"));
    const { text, strip } = await a.save(made("a", WITHOUT));
    expect(text.body).toBe(WITHOUT);
    expect(text.files[0]).toEqual(files("a")[0]);
    expect(strip).toEqual(STRIP);
  });

  it("stays out when the change was made here, by a save without an answer that the other device wrote on from", async () => {
    const { a, b, lost } = await twoDevices(made("old"));
    await lost(made("a"), true);
    await b.refresh(made("old"));
    b.shown();
    await b.save(made("a", `${BODY}\nfrom b`));
    const { text, strip } = await a.save(note(WITHOUT));
    expect(text.body).toBe(`${WITHOUT}\nfrom b`);
    expect(strip).toBeUndefined();
  });

  it.each([
    ["another person", { kind: "person" as const }, { id: "o_2", handle: "mai", name: "Mai", server: "" }],
    ["an agent", CODEX, undefined],
  ])("is never said to be what %s wrote elsewhere in the note, before it or after", async (_, by, author) => {
    for (const [mine, theirs] of [
      [note(WITHOUT), made("b")],
      [made("a"), note(WITHOUT)],
      [made("a"), made("b")],
    ] as const) {
      const { server, a, b, versions } = await twoDevices(made("old"));
      const elsewhere = () => {
        const { files: now, body } = versions.at(-1)!;
        server.agentPost("t_1", `${body}\nelsewhere ${versions.length}`, by, author);
        versions.at(-1)!.files = now;
      };
      elsewhere();
      await b.save(theirs);
      await b.keep();
      elsewhere();
      const { strip } = await a.save(mine);
      expect(strip).toEqual({ ...STRIP, action: "Show version 3", version: 3 });
    }
  });
});

it("a file the text never named is the changed one, and it is said", async () => {
  const plan = (sha: string): DraftText => ({ ...note("alpha"), files: [ref(sha, "plan.pdf", "application/pdf")] });
  for (const [mine, theirs] of [
    [note("alpha"), plan("b")],
    [plan("b"), note("alpha")],
  ] as const) {
    const { a, b } = await twoDevices(plan("old"));
    await b.save(theirs);
    const { text, strip } = await a.save(mine);
    expect(text.files).toEqual(plan("b").files);
    expect(strip).toEqual(STRIP);
  }
});
