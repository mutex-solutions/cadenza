// What a version says of the one its words were begun on: only while they are in none, whichever way they got into one.
import { createClient } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { noteServer } from "../test/noteServer.ts";
import { note } from "../test/noteWorld.ts";
import type { DraftText } from "./draftTexts.ts";
import { NoteHold } from "./noteHold.ts";
import { replacedIn } from "./noteTold.ts";

const LONG = { handle: "long", name: "Long" };
const MAI = { id: "", handle: "mai", name: "Mai", server: "" };

/** Long's note, open with who writes. */
async function begin(who: "mai" | "", ...bodies: string[]) {
  const server = noteServer();
  server.note("t_1", ...bodies);
  const client = createClient({ showsAuthors: "always", fetch: server.as(who, who && "Mai") });
  const hold = new NoteHold(client, { artifactId: "t_1", ...(who && { member: LONG }) });
  await hold.open();
  const begunOn = () => server.notes.get("t_1")!.versions.map((v) => v.written_on ?? 0);
  /** What the note says to them on a device that told nothing yet. */
  const reads = async (handle: string) => {
    const reader = createClient({ showsAuthors: "always", fetch: server.as(handle, handle) });
    return replacedIn(await reader.call("thread-view", { params: { id: "t_1" } }), [], handle ? LONG : undefined)?.text;
  };
  /** Saves it, and the editor shows all of it. */
  const save = async (text: DraftText) => {
    await hold.save(text);
    hold.shown();
  };
  return { server, client, hold, save, begunOn, reads };
}

it("words whose save got no answer are in that version, so the next one wasn't begun before it", async () => {
  const { server, hold, save, begunOn, reads } = await begin("mai", "one");
  server.personPost("t_1", "one Long");
  await hold.refresh(note("one Mai"), false);
  server.state.loseAnswer = true;
  await expect(hold.save(note("one Mai"))).rejects.toThrow();
  await save(note("one Mai and more"));
  expect(begunOn()).toEqual([0, 0, 1, 0]);
  expect(await reads("")).toBe("Mai changed lines you were writing.");
  expect(await reads("mai")).toBe("Long changed lines you were writing. Yours were kept.");
});

/** Long's save took the place of Mai's line and is in the draft only; then the server keeps it by itself. */
async function keptByItself() {
  const all = await begin("", "one\ntwo");
  all.server.personPost("t_1", "one Mai\ntwo", MAI);
  await all.save(note("one Long\ntwo"));
  expect(all.hold.told.writtenOn).toEqual({ written_on: 1 });
  all.server.idle();
  return all;
}

it.each([
  ["the next save hears of", async ({ save }: Awaited<ReturnType<typeof keptByItself>>) => save(note("one Long again\ntwo"))],
  ["the next reading finds", async ({ hold }) => void (await hold.refresh(note("one Long\ntwo")))],
  [
    "another's newer version stands on",
    async ({ hold, server }) => {
      server.agentPost("t_1", "one Long\ntwo Codex");
      await hold.refresh(note("one Long again\ntwo"), false);
    },
  ],
] as [string, (all: Awaited<ReturnType<typeof keptByItself>>) => Promise<void>][])(
  "words are in the version the server kept by itself that %s",
  async (_, then) => {
    const all = await keptByItself();
    await then(all);
    expect(all.hold.told.writtenOn).toEqual({});
    await all.save(note("one Long again\ntwo"));
    await all.hold.keep();
    expect(await all.reads("mai")).toBeUndefined();
    expect(await all.reads("")).toBeUndefined();
  },
);

it("words that were typed since an older copy of them went out are begun where they were, and nobody is told of that copy", async () => {
  const { server, client, hold, save, begunOn, reads } = await begin("mai", "one\ntwo");
  const outbox = NoteHold.from(client, hold.snapshot(note("one\ntwo Mai")));
  server.personPost("t_1", "one Long\ntwo");
  await outbox.save(note("one\ntwo Mai"));
  await save(note("one Mai\ntwo Mai again"));
  expect(begunOn().at(-1)).toBe(1);
  expect(await reads("")).toBe("Mai changed lines you were writing.");
  expect(await reads("mai")).toBe("Long changed lines you were writing. Yours were kept.");
  expect(await reads("lea")).toBe("Mai changed lines Long was writing.");
});

it("nothing more goes out than was asked, also when the editor doesn't show another's lines yet", async () => {
  const { server, hold } = await begin("mai", "one");
  server.personPost("t_1", "one\nLong");
  await hold.refresh(note("one"), false);
  const { text } = await hold.refresh(note("one Mai"), false);
  expect(text.body).toBe("one Mai\nLong");
  expect(server.memberSaves()).toEqual([]);
});

it("two versions of one's own from another device are no 'Someone'", async () => {
  const { server, hold } = await begin("", "one");
  server.personPost("t_1", "one phone");
  server.personPost("t_1", "one phone again");
  expect((await hold.refresh(note("one here"), false)).strip).toEqual({
    text: "Also changed on another device.",
    action: "Show version 3",
    version: 3,
  });
});

it("words that another's version has, too, are in it", async () => {
  const { server, hold } = await begin("mai", "one");
  server.personPost("t_1", "one Long");
  await hold.refresh(note("one Mai"), false);
  expect(hold.told.writtenOn).toEqual({ written_on: 1 });
  server.personPost("t_1", "one Mai");
  await hold.refresh(note("one Mai"), false);
  expect(hold.told.writtenOn).toEqual({});
});

it("who began the note here is told of the first line another replaced, also when they read it only then", async () => {
  const server = noteServer();
  const client = createClient({ showsAuthors: "always", fetch: server.as("") });
  const hold = new NoteHold(client);
  await hold.save(note("one"));
  await hold.keep();
  await hold.save(note("one Long"));
  await hold.keep();
  const id = hold.artifactId!;
  server.personPost(id, "one Mai", MAI);
  server.notes.get(id)!.versions.at(-1)!.written_on = 1;
  const again = NoteHold.from(client, hold.snapshot());
  await again.refresh(note("one Long"));
  expect(again.told.notice).toMatchObject({ text: "Mai changed lines you were writing.", version: 2 });
});
