// A picture of a note on two devices, as the note's page has it: what one of them did with it is never undone or lost
// without a word.
import { createClient } from "@cadenza/app-transport";
import { NoteHold, type DraftText } from "@cadenza/app-state";
import { CODEX, noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { forgetWords } from "../../../app/unsentWords.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import { sendUnsentNotes } from "./noteSending.ts";
import { startNote } from "./noteStart.ts";
import type { NoteView } from "./noteView.ts";
import { paper } from "./test/paper.ts";

const BODY = "alpha\n\n![Picture](photo.webp)\n\ndelta";
const STRIP = { text: "Also changed on another device.", action: "Show version 2", version: 2 };
const photo = (sha256: string) => [{ name: "photo.webp", sha256, size: 1, type: "image/webp" }];
const made = (sha256: string, body = BODY): DraftText => ({ title: "T", body, files: photo(sha256) });

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
  localStorage.clear();
});
afterEach(() => vi.useRealTimers());

/** A page on a note with the picture, and another device that has it open too. */
async function world() {
  const server = noteServer();
  server.note("t_1", BODY);
  const { versions } = server.notes.get("t_1")!;
  versions[0]!.files = photo("old");
  const net = { down: false, keeps: true };
  const client = createClient({
    fetch: (...args) =>
      net.down || (!net.keeps && String(args[0]).includes("/publish")) ? Promise.reject(new TypeError("network")) : server.fetch(...args),
  });
  const open = async (at: { artifactId?: string } = { artifactId: "t_1" }) => {
    const start = await startNote(client, "home", at);
    const p = paper(`${start.text.title}\n${start.text.body}`);
    const views: NoteView[] = [];
    const session = new NoteSession({ scope: "home", paper: p, show: (v) => views.push(v) }, start);
    const type = (body: string, files = session.attached()) => {
      p.value = `T\n${body}`;
      session.setFiles(files);
    };
    return { session, type, view: () => views.at(-1)! };
  };
  const other = new NoteHold(client, { artifactId: "t_1" });
  await other.open();
  return { server, versions, open, other, client, net };
}

it.each([true, false])(
  "a picture replaced in a page that was closed is told of once when the note opens next, kept as a version: %s",
  async (keeps) => {
    const { server, open, other, client, net } = await world();
    const { session, type } = await open();
    net.down = true;
    type(BODY, photo("a"));
    session.store();
    session.close();
    await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
    net.down = false;
    await other.save(made("b"));
    net.keeps = keeps;
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect([...server.drafts.values()][0]?.files).toEqual(photo("a"));
    const again = await open();
    expect(again.view().strip).toEqual(STRIP);
    again.session.seen();
    again.session.close();
    expect((await open()).view().strip).toBeUndefined();
  },
);

it.each([
  ["another person", { kind: "person" as const }, { id: "o_2", handle: "mai", name: "Mai", server: "" }],
  ["an agent", CODEX, undefined],
])(
  "a picture replaced in a page that was closed is told of once, and not as what %s wrote elsewhere in the note",
  async (_, by, author) => {
    const { server, versions, open, other, client, net } = await world();
    const { session, type } = await open();
    net.down = true;
    type(BODY, photo("a"));
    session.store();
    session.close();
    await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
    net.down = false;
    server.agentPost("t_1", `theirs\n${BODY}`, by, author);
    versions[1]!.files = photo("old");
    await other.save(made("b"));
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect(versions.map((v) => v.files[0]?.sha256)).toEqual(["old", "old", "b", "a"]);
    const said = [];
    for (let i = 0; i < 3; i++) {
      const again = await open();
      said.push(again.view().strip);
      again.session.seen();
      again.session.close();
    }
    expect(said).toEqual([{ ...STRIP, action: "Show version 3", version: 3 }, undefined, undefined]);
  },
);

it("a new note that was closed before its first answer, and changed elsewhere since, says so once when it opens", async () => {
  const { server, open, client, net } = await world();
  const { session, type } = await open({});
  type("one", []);
  server.state.loseAnswer = true;
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  net.down = true;
  type("one here", []);
  session.store();
  session.close();
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  net.down = false;
  const [draftId] = server.drafts.keys();
  const other = new NoteHold(client, { draftId });
  await other.open();
  await other.save({ title: "T", body: "one there", files: [] });
  await other.keep();
  const artifactId = other.artifactId!;
  expect(await sendUnsentNotes(client, "home")).toBe(0);
  expect(server.text(artifactId)).toBe("one here\none there");
  const said = [];
  for (let i = 0; i < 2; i++) {
    const again = await open({ artifactId });
    said.push(again.view().strip);
    again.session.seen();
    again.session.close();
  }
  expect(said).toEqual([{ text: "Also changed on another device." }, undefined]);
});

it("a picture taken out here that another device replaced is back in its place, and the page says so", async () => {
  const { server, open, other } = await world();
  const { session, type, view } = await open();
  await other.save(made("b"));
  type("alpha\n\ndelta");
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  expect(session.current()).toEqual(made("b"));
  expect(server.text("t_1")).toBe(BODY);
  expect(view().strip).toEqual(STRIP);
});

it("a picture replaced here that another device took out stays in its place, and the page says so", async () => {
  const { server, open, other } = await world();
  const { session, type, view } = await open();
  await other.save({ title: "T", body: "alpha\n\ndelta", files: [] });
  type(BODY, photo("a"));
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
  expect(session.current()).toEqual(made("a"));
  expect(server.text("t_1")).toBe(BODY);
  expect(view().strip).toEqual(STRIP);
});
