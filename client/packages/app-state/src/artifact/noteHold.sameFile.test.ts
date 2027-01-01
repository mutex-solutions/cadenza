// Two devices change a file the note already has, under its name: the one that saves last wins, and both hear of it.
import type { FileRef } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { note, twoDevices } from "../test/noteWorld.ts";
import type { DraftText } from "./draftTexts.ts";
import { NoteHold } from "./noteHold.ts";

const BODY = "alpha\n\n![Picture](photo.webp)\n\ndelta";
const file = (sha256: string, name = "photo.webp", type = "image/webp"): FileRef => ({ name, sha256, size: 1, type });
const withPhoto = (sha256: string, body = BODY): DraftText => ({ ...note(body), files: [file(sha256)] });
const OLD = withPhoto("old");
const STRIP = { text: "Also changed on another device.", action: "Show version 2", version: 2 };

const devices = (start = OLD) => twoDevices(start);

describe("a picture both devices replaced under its name", () => {
  for (const kept of [true, false])
    for (const how of ["the same editor", "one that goes on from what was stored"])
      it(`mine stays, and the strip names the version with the other's, ${kept ? "kept before" : "kept by this save"}: ${how}`, async () => {
        const { client, a, b, lost, versions } = await devices();
        await lost(withPhoto("a"));
        await b.save(withPhoto("b"));
        if (kept) await b.keep();
        const at = how === "the same editor" ? a : NoteHold.from(client, JSON.parse(JSON.stringify(a.snapshot(withPhoto("a")))));
        const { text, strip } = await at.save(withPhoto("a"));
        expect(text).toEqual(withPhoto("a"));
        expect(strip).toEqual(STRIP);
        expect(versions[1]?.files).toEqual([file("b")]);
      });

  it("the other device hears it too when its own is replaced", async () => {
    const { a, b } = await devices();
    await b.save(withPhoto("b"));
    await a.save(withPhoto("a"));
    const { text, strip } = await b.refresh(withPhoto("b"));
    expect(text).toEqual(withPhoto("a"));
    expect(strip).toEqual(STRIP);
  });

  it("the other device hears it from the version made of the other picture when its own save had got no answer", async () => {
    const { a, b, lost } = await devices();
    await lost(withPhoto("a"), true);
    expect((await a.save(withPhoto("a"))).strip).toBeUndefined();
    await b.save(withPhoto("b"));
    // Whether the other device had seen this one's picture is not known yet.
    expect(await a.refresh(withPhoto("a"))).toEqual({ text: withPhoto("b") });
    await b.keep();
    await a.refresh(withPhoto("b"));
    expect(a.told.notice).toEqual(STRIP);
  });

  it("the other device hears it also when it types on, and the server has kept the winner's by then", async () => {
    const { a, b, versions } = await devices();
    await b.save(withPhoto("b"));
    await a.save(withPhoto("a"));
    const { text, strip } = await b.save(withPhoto("b", `${BODY}\n\nfrom b`));
    expect(text).toEqual(withPhoto("a", `${BODY}\n\nfrom b`));
    expect(versions.map((v) => v.files[0]?.sha256)).toEqual(["old", "b", "a"]);
    expect(strip).toEqual(STRIP);
  });

  it("the other device hears it also when the app was closed in between", async () => {
    const { client, a, b } = await devices();
    await b.save(withPhoto("b"));
    const again = NoteHold.from(client, JSON.parse(JSON.stringify(b.snapshot())));
    await a.save(withPhoto("a"));
    const { text, strip } = await again.refresh(withPhoto("b"));
    expect(text).toEqual(withPhoto("a"));
    expect(strip).toEqual(STRIP);
  });

  it("who replaced their own picture once more hears nothing when the other device only wrote words", async () => {
    const { a, b } = await devices();
    await b.save(withPhoto("b"));
    await a.save(withPhoto("old", `${BODY}\n\nfrom a`));
    const { text, strip } = await b.save(withPhoto("b2"));
    expect(text).toEqual(withPhoto("b2", `${BODY}\n\nfrom a`));
    expect(strip).toBeUndefined();
  });

  it("a device that only read the picture hears nothing when who had put it there puts another", async () => {
    const { a, b } = await devices();
    await a.save(withPhoto("a"));
    await b.refresh(OLD);
    b.shown();
    await a.keep();
    await a.save(withPhoto("a2"));
    expect((await b.refresh(withPhoto("a"))).strip).toBeUndefined();
  });

  it("the other device hears it when it opens the note next, and once", async () => {
    const { client, a, b } = await devices();
    await b.save(withPhoto("b"));
    const { strip } = await a.save(withPhoto("a"));
    expect(strip).toEqual(STRIP);
    a.shown();
    await a.keep();
    const open = async () => {
      const page = new NoteHold(client, { artifactId: "t_1" });
      page.told.know(b.told.snapshot());
      await page.open();
      return page.told.notice;
    };
    expect(await open()).toEqual(STRIP);
    b.told.add(2);
    expect(await open()).toBeUndefined();
  });

  it("the other device hears nothing when its picture was replaced long after, by somebody who saw it", async () => {
    const { server, a, b } = await devices();
    await b.save(withPhoto("b"));
    await b.keep();
    await a.refresh(OLD);
    a.shown();
    server.state.clock += 61_000;
    await a.save(withPhoto("a"));
    expect((await b.refresh(withPhoto("b"))).strip).toBeUndefined();
  });

  it("names the version with the other picture when one's own words were kept before it", async () => {
    const { a, b, versions } = await devices();
    await b.save(withPhoto("old", `${BODY}\n\nfrom b`));
    await b.keep();
    await b.save(withPhoto("b", `${BODY}\n\nfrom b`));
    const { strip } = await a.save(withPhoto("a"));
    expect(versions.map((v) => v.files[0]?.sha256)).toEqual(["old", "old", "b"]);
    expect(strip).toEqual({ text: "Also changed on another device.", action: "Show version 3", version: 3 });
  });

  it("only the device that comes back hears it when no version has the first picture", async () => {
    const { a, b } = await devices(note("alpha"));
    await b.save(OLD);
    await a.refresh(note("alpha"));
    a.shown();
    await b.save(withPhoto("b"));
    expect((await a.save(withPhoto("a"))).strip).toEqual(STRIP);
    // Nothing tells it whether the other one was made from its own picture: see the next group.
    expect(await b.refresh(withPhoto("b"))).toEqual({ text: withPhoto("a") });
  });

  it("the other device is not sent to a version with its words and another picture", async () => {
    const { a, b, versions } = await devices();
    await b.save(withPhoto("b"));
    await a.save(withPhoto("a"));
    versions[1]!.files = [file("c")];
    expect((await b.refresh(withPhoto("b"))).strip).toBeUndefined();
  });

  it("is said also when the picture is replaced here before the other one shows", async () => {
    const { a, b } = await devices();
    await b.save(withPhoto("b"));
    await b.keep();
    expect((await a.refresh(OLD)).strip).toBeUndefined();
    const { strip } = await a.show({ text: () => withPhoto("a"), apply: async () => true });
    expect(strip).toEqual(STRIP);
  });

  it("names the agent that replaced it", async () => {
    const { server, a, versions } = await devices();
    server.agentPost("t_1", BODY);
    versions.at(-1)!.files = [file("b")];
    const { text, strip } = await a.save(withPhoto("a"));
    expect(text.files).toEqual([file("a")]);
    expect(strip).toMatchObject({ text: expect.stringMatching(/^Codex on vm-03 /), version: 2 });
  });

  it("is the same for a drawing with its picture", async () => {
    const drawn = (sha: string): DraftText => ({
      ...note("![Map](map.excalidraw)"),
      files: [file(sha, "map.excalidraw", "application/json"), file(`png-${sha}`, `drawing-${sha}.png`, "image/png")],
    });
    const { a, b, versions } = await devices(drawn("old"));
    await b.save(drawn("b"));
    const { text, strip } = await a.save(drawn("a"));
    expect(text.files[0]?.sha256).toBe("a");
    expect(versions[1]?.files[0]?.sha256).toBe("b");
    expect(strip).toEqual(STRIP);
  });
});

describe("nothing is said", () => {
  it.each([
    ["both have the same bytes", withPhoto("a"), withPhoto("a"), "a"],
    ["only this device replaced it", withPhoto("a"), withPhoto("old", `${BODY}\n\nmore`), "a"],
    ["only the other device replaced it", withPhoto("old", `${BODY}\n\nmore`), withPhoto("b"), "b"],
  ])("when %s", async (_, mine, theirs, wins) => {
    const { a, b, lost } = await devices();
    await lost(mine);
    await b.save(theirs);
    const { text, strip } = await a.save(mine);
    expect(text.files).toEqual([file(wins)]);
    expect(strip).toBeUndefined();
    expect((await b.refresh(theirs)).strip).toBeUndefined();
  });

  it("when the other device took the picture out, which a version has from here", async () => {
    const { a, b } = await devices();
    await a.save(withPhoto("a"));
    await b.refresh(OLD);
    b.shown();
    await b.save(note("alpha\n\ndelta"));
    const { text, strip } = await a.refresh(withPhoto("a"));
    expect(text).toEqual(note("alpha\n\ndelta"));
    expect(strip).toBeUndefined();
  });

  it("when a save that arrived without its answer was replaced by both, here with another picture", async () => {
    const { a, b, lost, versions } = await devices();
    await lost(withPhoto("a"), true);
    await b.save(withPhoto("b"));
    expect(versions.map((v) => v.files[0]?.sha256)).toEqual(["old", "a"]);
    // The strip names the other device's version, never the one with the picture that was given up here.
    const { text, strip } = await a.save(withPhoto("a2"));
    expect(text).toEqual(withPhoto("a2"));
    expect(strip).not.toMatchObject({ version: 2 });
  });

  it("when the other device wrote words and never replaced the picture it had added, which no version has yet", async () => {
    const { a, b } = await devices(note("alpha"));
    await b.save(OLD);
    await a.refresh(note("alpha"));
    a.shown();
    await b.save(withPhoto("old", `${BODY}\n\nfrom b`));
    expect((await a.save(withPhoto("a"))).strip).toBeUndefined();
    const { text, strip } = await b.refresh(withPhoto("old", `${BODY}\n\nfrom b`));
    expect(text).toEqual(withPhoto("a", `${BODY}\n\nfrom b`));
    expect(strip).toBeUndefined();
  });

  for (const next of ["a", "a2"]) {
    const then = `and ${next === "a" ? "the same picture goes out again" : "it was replaced once more here"}`;

    it.each([
      ["only the draft has it", false],
      ["a version has it", true],
    ])(`of an own save that arrived without its answer, ${then}: %s`, async (_, kept) => {
      const { server, a, lost } = await devices();
      await lost(withPhoto("a"), true);
      if (kept) server.idle();
      const { text, strip } = await a.save(withPhoto(next));
      expect(text).toEqual(withPhoto(next));
      expect(strip).toBeUndefined();
    });

    it.each([
      ["the last", [], []],
      ["the first of two", [], [withPhoto("a3")]],
      ["the middle one of three", [withPhoto("a0")], [withPhoto("a3")]],
    ])(`when the other device wrote on from it, ${then}: %s`, async (_, before, after) => {
      const { server, a, b, lost } = await devices();
      for (const text of before) await lost(text);
      await lost(withPhoto("a"), true);
      for (const text of after) await lost(text);
      const { text: seen } = await b.refresh(OLD);
      b.shown();
      await b.save({ ...seen, body: `${BODY}\n\nfrom b` });
      const { text, strip } = await a.save(withPhoto(next));
      expect(text).toEqual(withPhoto(next, `${BODY}\n\nfrom b`));
      expect(strip).toBeUndefined();
      expect(server.text("t_1")).toBe(text.body);
    });
  }
});

it("an own save that arrived without its answer was replaced by the other device: the strip names its version", async () => {
  const { server, a, b, lost, versions } = await devices();
  await lost(withPhoto("a"), true);
  // The other device had not seen it.
  await b.save(withPhoto("b"));
  expect(versions[1]?.files).toEqual([file("a")]);
  const { text, strip } = await a.save(withPhoto("a"));
  expect(text).toEqual(withPhoto("b"));
  expect(server.text("t_1")).toBe(BODY);
  expect(strip).toEqual(STRIP);
});

it("a file no line names was taken out by an own save without an answer, and both put in another: no strip names the version without one", async () => {
  const listed = (sha256: string) => withPhoto(sha256, "alpha");
  const { a, b, lost, versions } = await devices(listed("old"));
  await lost(note("alpha"), true);
  await b.save(listed("b"));
  expect(versions[1]?.files).toEqual([]);
  const { text, strip } = await a.save(listed("a"));
  expect(text.files).toEqual([file("a", "photo-2.webp"), file("b")]);
  expect(strip).toBeUndefined();
});
