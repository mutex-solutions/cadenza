// Two devices add pictures to one note while one of them has no answer from the server: no picture is lost, none is there twice.
import { createClient } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { note, world } from "../test/noteWorld.ts";
import { attachedFile } from "./attached.ts";
import type { DraftText } from "./draftTexts.ts";
import { MAX_FILES } from "./keptFiles.ts";
import { NoteHold } from "./noteHold.ts";

const file = (sha256: string, name = "photo.webp"): FileRef => ({ name, sha256, size: 1, type: "image/webp" });
/** The base with these pictures at its end, as the editor puts them there. */
const withPictures = (...files: FileRef[]): DraftText => ({
  ...note(`${["alpha", "delta", ...files.map((f) => `![Picture](${f.name})`)].join("\n\n")}\n`),
  files,
});
const BASE = "alpha\n\ndelta";
/** What each picture of a text draws. */
const drawn = ({ body, files }: DraftText) =>
  [...body.matchAll(/!\[[^\]]*\]\(([^)]+)\)/g)].map((m) => attachedFile(files, m[1] ?? "")?.sha256);
const hashes = ({ files }: DraftText) => files.map((f) => f.sha256).sort();

/** Device a, whose connection can end, and device b, both on t_1. */
async function devices(start: DraftText = note(BASE)) {
  const { server, hold } = world();
  server.note("t_1", start.body);
  server.notes.get("t_1")!.versions[0]!.files = start.files;
  const net = { away: false };
  const client = createClient({
    fetch: (...args) => (net.away ? Promise.reject(new TypeError("network")) : server.fetch(...args)),
  });
  const a = new NoteHold(client, { artifactId: "t_1" });
  const b = hold({ artifactId: "t_1" });
  await a.open();
  await b.open();
  /** a saves without an answer; arrives: the server has it all the same. */
  const lost = async (text: DraftText, arrives = false) => {
    if (arrives) server.state.loseAnswer = true;
    else net.away = true;
    await expect(a.save(text)).rejects.toThrow();
    net.away = false;
  };
  /** What a sent is a version, and an agent changed its words and left its pictures. */
  const agentOn = (body: string) => {
    server.idle();
    const { versions } = server.notes.get("t_1")!;
    const { files } = versions.at(-1)!;
    server.agentPost("t_1", body);
    versions.at(-1)!.files = files;
  };
  /** The server's text now. */
  const now = (): DraftText => [...server.drafts.values()][0] ?? server.notes.get("t_1")!.versions.at(-1)!;
  return { server, client, a, b, lost, agentOn, now };
}

describe("a picture of one name at the same place on two devices", () => {
  const mine = withPictures(file("a"));
  const theirs = withPictures(file("b"));

  for (const kept of [true, false])
    for (const how of ["the same editor", "one that goes on from what was stored"])
      it(`both stay, each line with its own bytes, ${kept ? "a version" : "only the draft"} has the other: ${how}`, async () => {
        const { server, client, a, b, lost, now } = await devices();
        await lost(mine);
        await b.save(theirs);
        if (kept) await b.keep();
        const at = how === "the same editor" ? a : NoteHold.from(client, JSON.parse(JSON.stringify(a.snapshot(mine))));
        const { text, strip } = await at.save(mine);
        expect(drawn(text).sort()).toEqual(["a", "b"]);
        expect(hashes(text)).toEqual(["a", "b"]);
        expect(text.body).toContain("![Picture](photo.webp)");
        expect(text.body).toContain("![Picture](photo-2.webp)");
        expect(strip).toBeUndefined();
        expect(now()).toMatchObject({ body: text.body, files: text.files });
        expect(server.text("t_1")).toBe(text.body);
      });

  it("both stay when the save was the first or a middle one of several without an answer", async () => {
    for (const tries of [
      [mine, { ...mine, body: `${mine.body}more` }],
      [note(`${BASE}!`), mine, { ...mine, body: `${mine.body}more` }],
    ]) {
      const { a, b, lost } = await devices();
      for (const text of tries) await lost(text);
      await b.save(theirs);
      await b.keep();
      const { text } = await a.save(tries.at(-1)!);
      expect(drawn(text).sort()).toEqual(["a", "b"]);
      expect(text.body).toContain("more");
    }
  });

  it("both lines stay when a server says no hash of the version's file: then nobody knows whose save it is", async () => {
    const { server, a, b, lost } = await devices();
    await lost(mine);
    await b.save(theirs);
    await b.keep();
    server.drafts.clear();
    delete (server.notes.get("t_1")!.versions.at(-1)!.files[0] as Partial<FileRef>).sha256;
    const { text } = await a.save(mine);
    expect(text.body).toContain("![Picture](photo.webp)");
    expect(text.body).toContain("![Picture](photo-2.webp)");
    expect(text.files).toEqual([file("a", "photo-2.webp")]);
    // Without its hash that picture can't be attached again: the version still has it.
    expect(server.versions("t_1")[1]).toBe(theirs.body);
  });

  it("is there once when both have the same words and the same picture", async () => {
    const { a, b, lost } = await devices();
    await lost(mine);
    await b.save(mine);
    await b.keep();
    const { text, strip } = await a.save(mine);
    expect(text).toEqual(mine);
    expect(strip).toBeUndefined();
  });

  it("the first come stay when there are more than a note takes, and those left out are named", async () => {
    const { a, b, lost } = await devices();
    const many = (who: string) => withPictures(...Array.from({ length: 11 }, (_, i) => file(`${who}${i}`, `photo-${i + 1}.webp`)));
    await lost(many("a"));
    await b.save(many("b"));
    await b.keep();
    const { text, strip } = await a.save(many("a"));
    expect(text.files).toHaveLength(MAX_FILES);
    expect(hashes(text).filter((h) => h.startsWith("b"))).toHaveLength(11);
    for (const f of many("b").files) expect(drawn(text)).toContain(f.sha256);
    expect(strip?.text).toMatch(/\.webp and .*\.webp weren't added: you can attach up to 20 files\.$/);
  });
});

it("pictures of different names at the same place both stay", async () => {
  const { a, b, lost } = await devices();
  const mine = withPictures(file("a", "harbour.webp"));
  await lost(mine);
  await b.save(withPictures(file("b", "market.webp")));
  await b.keep();
  const { text } = await a.save(mine);
  expect(drawn(text).sort()).toEqual(["a", "b"]);
});

it("a picture taken out on one device stays out, and the one the other device added stays", async () => {
  const start = withPictures(file("old", "old.webp"));
  const without = note(`${BASE}\n`);
  const more = withPictures(file("old", "old.webp"), file("new"));
  for (const [mine, theirs] of [
    [without, more],
    [more, without],
  ] as const) {
    const { a, b, lost } = await devices(start);
    await lost(mine);
    await b.save(theirs);
    await b.keep();
    const { text } = await a.save(mine);
    expect(drawn(text)).toEqual(["new"]);
    expect(hashes(text)).toEqual(["new"]);
  }
});

describe("a save with a picture that arrived without its answer", () => {
  const mine = withPictures(file("a"));

  it.each([
    ["only the draft has it", false],
    ["a version has it", true],
  ])("is known as this device's own when nobody else wrote: %s", async (_, kept) => {
    const { server, a, lost, now } = await devices();
    await lost(mine, true);
    if (kept) server.idle();
    const next = { ...mine, body: mine.body.replace("alpha", "alpha and more") };
    const { text, strip } = await a.save(next);
    expect(text).toEqual(next);
    expect(strip).toBeUndefined();
    expect(now()).toMatchObject({ body: next.body, files: next.files });
  });

  it("has its picture once after an agent changed the line above it", async () => {
    const { a, lost, agentOn } = await devices();
    await lost(mine, true);
    agentOn(mine.body.replace("delta", "delta agent"));
    const { text, strip } = await a.save(mine);
    expect(drawn(text)).toEqual(["a"]);
    expect(text.body).toContain("delta agent");
    expect(strip).toBeUndefined();
  });

  it("is known also as the middle one of three, under a title written with it, after the note was renamed elsewhere", async () => {
    const { server, a, lost, agentOn } = await devices();
    const titled = { ...mine, title: "Trip" };
    await lost({ ...titled, body: `${mine.body}m` });
    await lost({ ...titled, body: `${mine.body}more` }, true);
    await lost({ ...titled, body: `${mine.body}more words` });
    for (const d of server.drafts.values()) d.title = "Trip to Hue";
    agentOn(`${mine.body.replace("delta", "delta agent")}more`);
    const { text } = await a.save({ ...titled, body: `${mine.body}more words` });
    expect(drawn(text)).toEqual(["a"]);
    expect(text.body).toContain("delta agent");
    expect(text.body.match(/more/g)).toHaveLength(1);
  });
});
