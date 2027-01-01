// Two people and an agent on one note in random orders, with the pages as they save: every line is in some version, and
// whoever's line isn't in the newest one is told of it, once.
import { noteServer } from "@cadenza/app-state/test/notes";
import { manyTogether, type TogetherApp, type TogetherPage } from "@cadenza/app-state/test/together";
import { MEMBER_SAVE_AFTER_MS } from "@cadenza/app-state";
import { createClient, type Client } from "@cadenza/app-transport";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { forgetWords } from "../../../app/unsentWords.ts";
import { NoteSession } from "./noteSession.ts";
import type { NoteView } from "./noteView.ts";
import { startNote } from "./noteStart.ts";
import { sendUnsentNotes } from "./noteSending.ts";
import { paper } from "./test/paper.ts";

// Each person has a browser of their own, and the test has one: what each was told of goes under their name.
let person = "";
const stores = vi.hoisted(() => new Map<string, string | null>());
vi.mock("../../../app/kept.ts", async (actual) => {
  const kept = await actual<typeof import("../../../app/kept.ts")>();
  const mine = (key: string) => `${person} ${key}`;
  return {
    ...kept,
    read: (key: string) => (key === kept.TOLD_KEY ? (stores.get(mine(key)) ?? null) : kept.read(key)),
    write: (key: string, value: string | null) => void (key === kept.TOLD_KEY ? stores.set(mine(key), value) : kept.write(key, value)),
  };
});

const settle = async (ms = 0) => {
  await vi.advanceTimersByTimeAsync(ms);
  for (let i = 0; i < 4; i++) await vi.advanceTimersByTimeAsync(0);
};

const app = (): TogetherApp => ({
  async open({ handle, client }): Promise<TogetherPage> {
    person = handle;
    let dead = false;
    const own: Client = { ...client, call: (...args) => (dead ? Promise.reject(new TypeError("closed")) : client.call(...args)) };
    const start = await startNote(own, `of-${handle}`, { artifactId: "t_1" });
    const theirs = !!handle;
    const p = paper(`${start.text.title}\n${start.text.body}`);
    let view: NoteView | undefined;
    const session = new NoteSession({ scope: `of-${handle}`, paper: p, show: (v) => (view = v) }, start);
    const as = <T>(f: () => T): T => {
      person = handle;
      return f();
    };
    await settle();
    return {
      body: () => p.text().body,
      type: (body) => {
        p.value = `${p.text().title}\n${body}`;
        session.changed();
      },
      pause: () => settle(theirs ? MEMBER_SAVE_AFTER_MS : 1000),
      heard: () => as(() => (session.heard(true), void (dead || theirs || session.flush(true).catch(() => undefined)), settle())),
      strip: () => view?.strip,
      ok: () => as(() => session.hideStrip()),
      leave: () =>
        as(() => {
          session.seen();
          void session.leave();
          session.close();
          return settle();
        }),
      close: () =>
        as(() => {
          session.seen();
          void session.leave("hide");
          dead = true;
          session.close();
          return settle();
        }),
    };
  },
  async send({ handle, client }) {
    await sendUnsentNotes(client, `of-${handle}`).catch(() => undefined);
    await settle();
  },
});

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

declare const process: { env: Record<string, string | undefined> };
/** A few in every run; as many as wanted by hand. */
const ORDERS = Number(process.env.TOGETHER_ORDERS ?? 150);
const FROM = Number(process.env.TOGETHER_FROM ?? 1);

it.each([
  ["the owner and a member", ["", "mai"]],
  ["two members", ["lea", "mai"]],
] as [string, [string, string]][])(
  "%s and an agent: no line is lost, and who lost one from the newest version is told once",
  async (_, two) => {
    const out = await manyTogether(
      () => {
        forgetWords();
        stores.clear();
        return app();
      },
      two,
      FROM,
      ORDERS,
    );
    if (process.env.TOGETHER_ORDERS)
      console.log(JSON.stringify({ two, orders: ORDERS, told: out.told, alone: out.alone, kinds: out.kinds }));
    expect(out.first.join("\n\n")).toBe("");
    expect(out.told).toBeGreaterThan(0);
  },
  120_000,
);

/** Mai writes in Long's note, both with a page open, and Codex saves another change of the line she is writing in. */
async function lineOfBoth() {
  forgetWords();
  stores.clear();
  const server = noteServer();
  server.note("t_1", "alpha\n\nbeta");
  const client = (handle: string) => createClient({ showsAuthors: "always", fetch: server.as(handle, handle && "Mai") });
  const long = { handle: "", client: client("") };
  const mai = { handle: "mai", client: client("mai") };
  const pages = { long: await app().open(long), mai: await app().open(mai) };
  pages.mai.type("alpha MAI\n\nbeta");
  server.agentPost("t_1", "alpha CODEX\n\nbeta GAMMA");
  await pages.long.heard();
  await pages.mai.heard();
  return { server, long, mai, pages, sent: () => server.memberSaves() };
}

const KEPT = "Codex on vm-03 changed lines you were writing. Yours were kept.";

it("a member who writes meets a newer version at once, and nothing goes out for it", async () => {
  const { pages, sent, server } = await lineOfBoth();
  expect(pages.mai.body()).toBe("alpha MAI\n\nbeta GAMMA");
  expect(pages.mai.strip()).toMatchObject({ text: KEPT, version: 2 });
  expect(sent()).toEqual([]);
  await pages.mai.pause();
  expect(sent()).toMatchObject([{ base_version: 2, body: "alpha MAI\n\nbeta GAMMA", files: [] }]);
  expect(server.versions("t_1")).toHaveLength(3);
});

it("a line that was replaced is told to who opens the note next, and once", async () => {
  const { pages, long } = await lineOfBoth();
  await pages.long.leave();
  await pages.mai.leave();
  const again = await app().open(long);
  expect(again.strip()).toEqual({ text: "Mai changed lines Codex on vm-03 was writing.", action: "Show version 2", version: 2 });
  await again.leave();
  expect((await app().open(long)).strip()).toBeUndefined();
});

it("the message of a save on leaving waits for who left", async () => {
  const { server, mai, pages } = await lineOfBoth();
  pages.mai.ok();
  // Long writes the line, and Mai's page is closed before it hears of that.
  pages.mai.type("alpha MAI AGAIN\n\nbeta GAMMA");
  server.personPost("t_1", "alpha LONG\n\nbeta GAMMA");
  await pages.mai.leave();
  expect(server.versions("t_1").at(-1)).toBe("alpha MAI AGAIN\n\nbeta GAMMA");
  const again = await app().open(mai);
  expect(again.strip()).toEqual({ text: "Long changed lines you were writing. Yours were kept.", action: "Show version 3", version: 3 });
});

it("what comes while nobody looks at the page is said again, also when something newer took its place", async () => {
  forgetWords();
  stores.clear();
  const server = noteServer();
  server.note("t_1", "alpha\n\nbeta", "alpha LONG\n\nbeta");
  const long = { handle: "", client: createClient({ showsAuthors: "always", fetch: server.as("") }) };
  const page = await app().open(long);
  const looks = vi.spyOn(document, "visibilityState", "get").mockReturnValue("hidden");
  const over = async (body: string, written_on: number) => {
    server.personPost("t_1", body, { id: "", handle: "mai", name: "Mai", server: "" });
    server.notes.get("t_1")!.versions.at(-1)!.written_on = written_on;
    await page.heard();
  };
  await over("alpha MAI\n\nbeta", 1);
  expect(page.strip()).toMatchObject({ text: "Mai changed lines you were writing.", version: 2 });
  server.personPost("t_1", "alpha MAI\n\nbeta LONG");
  await over("alpha MAI\n\nbeta MAI", 3);
  expect(page.strip()?.version).toBe(4);
  looks.mockRestore();
  await page.leave();
  const again = await app().open(long);
  expect(again.strip()?.version).toBe(2);
  await again.leave();
  expect((await app().open(long)).strip()).toBeUndefined();
});

it("a browser that has the note for the first time, or again after a sign-out, tells nothing old", async () => {
  const { pages, long, mai, server } = await lineOfBoth();
  await pages.long.leave();
  await pages.mai.leave();
  stores.clear();
  const first = await app().open(long);
  expect(first.strip()).toBeUndefined();
  await first.leave();
  // What is replaced from then on is told.
  const writes = await app().open(mai);
  writes.type("alpha MAI\n\nbeta MAI");
  server.personPost("t_1", "alpha MAI\n\nbeta LONG");
  await writes.leave();
  expect((await app().open(long)).strip()).toMatchObject({ text: "Mai changed lines you were writing.", version: 4 });
});

it("a line that is replaced after the tab was closed without a word is told when the note opens again", async () => {
  forgetWords();
  stores.clear();
  const server = noteServer();
  server.note("t_1", "alpha", "alpha LONG");
  const long = { handle: "", client: createClient({ showsAuthors: "always", fetch: server.as("") }) };
  await app().open(long);
  server.personPost("t_1", "alpha MAI", { id: "", handle: "mai", name: "Mai", server: "" });
  server.notes.get("t_1")!.versions.at(-1)!.written_on = 1;
  expect((await app().open(long)).strip()?.version).toBe(2);
});
