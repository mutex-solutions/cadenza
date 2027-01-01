// Two people and an agent on one note in random orders, with the phone's pages and its outbox: every line is in some
// version, and whoever's line isn't in the newest one is told of it, once.
import { MEMBER_SAVE_AFTER_MS, mergeNote, NoteHold, NoteWaits, type NoteHoldState } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { manyTogether, type TogetherApp, type TogetherPage } from "@cadenza/app-state/test/together";
import { ApiError, createClient, type Client } from "@cadenza/app-transport";
import { expect, it } from "vitest";
import { memoryDisk } from "../../test/noteDisk";
import { sendWaiting } from "./outbox";
import { NoteSession } from "./session";
import type { NoteLink } from "./sessionState";
import { NoteStore } from "./store";
import { NOTE_PAUSE_MS } from "./timing";

const settle = async () => {
  for (let i = 0; i < 3; i++) await new Promise<void>((r) => void setImmediate(() => r()));
};
const away = (e: unknown) => !(e instanceof ApiError) || e.status === 0;
const LONG = { handle: "", name: "Long" };

/** What the page asks of the hold goes through; seen is what the person had before them. */
function linkOf(hold: NoteHold): NoteLink {
  return Object.assign(Object.create(hold) as NoteHold, {
    seen: (version: number | undefined) => void hold.told.add(version),
    save: (mine: Parameters<NoteHold["save"]>[0]) => hold.save(mine),
    refresh: (...a: Parameters<NoteHold["refresh"]>) => hold.refresh(...a),
    open: (mine?: Parameters<NoteHold["open"]>[0]) => hold.open(mine),
    show: (editor: Parameters<NoteHold["show"]>[0]) => hold.show(editor),
    keep: () => hold.keep(),
    snapshot: (next?: Parameters<NoteHold["snapshot"]>[0]) => hold.snapshot(next),
  });
}

/** One open note page on a phone: the session, an editor that takes every text, and timers the test runs. */
function pageOn(store: NoteStore, hold: NoteHold, record: Awaited<ReturnType<NoteStore["find"]>>) {
  const page = { timers: [] as { f: () => void; ms: number }[], text: record?.text ?? { title: "", body: "", files: [] } };
  const session = new NoteSession({
    store,
    key: record?.key ?? "n1",
    link: linkOf(hold),
    record,
    resumed: !!record?.state,
    apply: async (next, from) => {
      if (JSON.stringify(page.text) !== JSON.stringify(from)) return false;
      page.text = next;
      return true;
    },
    merge: mergeNote,
    waits: (e) => (e instanceof NoteWaits ? e : undefined),
    away,
    errorText: String,
    now: () => 1,
    setTimer: (f, ms) => {
      const t = { f, ms };
      page.timers.push(t);
      return t;
    },
    clearTimer: (t) => void (page.timers = page.timers.filter((x) => x !== t)),
    onChange: () => undefined,
  });
  /** Runs what waits for a pause in typing. */
  const pause = (...after: number[]) => {
    for (const t of page.timers.filter((x) => after.includes(x.ms))) {
      page.timers = page.timers.filter((x) => x !== t);
      t.f();
    }
  };
  return Object.assign(page, { session, pause });
}

function phones(): TogetherApp {
  /** Each person's phone: its files stay when the app is closed. */
  const disks = new Map<string, ReturnType<typeof memoryDisk>>();
  const stores = new Map<string, NoteStore>();
  const open = new Set<string>();
  const storeOf = (handle: string) => {
    const disk = disks.get(handle) ?? memoryDisk();
    disks.set(handle, disk);
    const store = stores.get(handle) ?? new NoteStore(disk);
    stores.set(handle, store);
    return store;
  };
  return {
    async open({ handle, client }): Promise<TogetherPage> {
      const store = storeOf(handle);
      const life = { dead: false };
      const own: Client = { ...client, call: (...args) => (life.dead ? Promise.reject(new TypeError("closed")) : client.call(...args)) };
      const record = await store.find({ artifactId: "t_1" });
      const at = { artifactId: "t_1", ...(handle && { member: LONG }) };
      const hold = record?.state ? NoteHold.from(own, record.state as NoteHoldState) : new NoteHold(own, at);
      const page = pageOn(store, hold, record);
      const { session } = page;
      open.add(handle);
      await session.start();
      await settle();
      page.text = session.state.text;
      return {
        body: () => page.text.body,
        type: (body) => session.typed((page.text = { ...page.text, body })),
        pause: async () => {
          page.pause(NOTE_PAUSE_MS, ...(handle ? [MEMBER_SAVE_AFTER_MS] : []));
          await settle();
        },
        heard: async () => {
          session.retry(true);
          session.changed();
          await settle();
        },
        strip: () => session.state.strip,
        ok: () => session.dismissStrip(),
        leave: async () => {
          await session.leave();
          open.delete(handle);
          await settle();
        },
        // Away first, as the system does it; then the app ends, and starts again with its files alone.
        close: async () => {
          session.seen();
          const kept = session.keep();
          life.dead = true;
          await kept;
          await settle();
          session.gone();
          stores.delete(handle);
          open.delete(handle);
        },
      };
    },
    async send({ handle, client }) {
      const link = (r: { state?: unknown }) => {
        const hold = NoteHold.from(client, r.state as NoteHoldState);
        hold.unseen = true;
        return hold;
      };
      await sendWaiting(storeOf(handle), { open: () => open.has(handle), link, away });
      await settle();
    },
  };
}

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
    const out = await manyTogether(phones, two, FROM, ORDERS);
    if (process.env.TOGETHER_ORDERS)
      console.log(JSON.stringify({ two, orders: ORDERS, told: out.told, alone: out.alone, kinds: out.kinds }));
    expect(out.first.join("\n\n")).toBe("");
    expect(out.told).toBeGreaterThan(0);
  },
  120_000,
);

it("a newer version comes in around what a member writes, and nothing goes out for it", async () => {
  const server = noteServer();
  server.note("t_1", "alpha\n\nbeta");
  const page = await phones().open({ handle: "mai", client: createClient({ showsAuthors: "always", fetch: server.as("mai", "Mai") }) });
  page.type("alpha MAI\n\nbeta");
  server.agentPost("t_1", "alpha CODEX\n\nbeta GAMMA");
  await page.heard();
  expect(page.body()).toBe("alpha MAI\n\nbeta GAMMA");
  expect(page.strip()).toMatchObject({ text: "Codex on vm-03 changed lines you were writing. Yours were kept.", version: 2 });
  expect(server.memberSaves()).toEqual([]);
  await page.pause();
  expect(server.memberSaves()).toMatchObject([{ base_version: 2, body: "alpha MAI\n\nbeta GAMMA", written_on: 1 }]);
});
