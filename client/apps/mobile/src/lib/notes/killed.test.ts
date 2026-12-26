// Pages of the phone against the rules of the real hold: the app killed between hearing of another device's text and
// showing it, a choice that is out of date, a sign-out in the middle of a save.
import { createClient } from "@cadenza/app-transport";
import { mergeNote, NoteHold, NoteWaits, whileSignedIn, type DraftText, type NoteHoldState } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { expect, it } from "vitest";
import { memoryDisk } from "../../test/noteDisk";
import { moveToSource, type MoveLink } from "./move";
import { sendWaiting } from "./outbox";
import { NoteSession, type SessionDeps } from "./session";
import { NoteStore, type NoteRecord } from "./store";

const T = (body: string): DraftText => ({ title: "T", body, files: [] });
const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0));
};

/** The hold as Move has it. */
const moveLink = (hold: NoteHold): MoveLink => Object.assign(hold, { takeBack: (mine: DraftText) => hold.deleteNew(mine) });

function phone(
  client: ReturnType<typeof createClient>,
  disk: ReturnType<typeof memoryDisk>,
  hold?: NoteHold,
  record?: NoteRecord,
  store = new NoteStore(disk),
) {
  const editor = { text: record?.text ?? T(""), stuck: false, refuse: 0 };
  const never = new Promise<boolean>(() => undefined);
  const deps: SessionDeps = {
    store,
    key: "n1",
    link: hold,
    record,
    resumed: !!record,
    apply: (next, from) => {
      if (editor.stuck) return never;
      if (editor.refuse-- > 0) return Promise.resolve(false);
      if (JSON.stringify(editor.text) !== JSON.stringify(from)) return Promise.resolve(false);
      editor.text = next;
      return Promise.resolve(true);
    },
    merge: mergeNote,
    waits: (e) => (e instanceof NoteWaits ? e : undefined),
    away: () => false,
    errorText: String,
    now: () => 1,
    setTimer: () => 0,
    clearTimer: () => undefined,
    onChange: () => undefined,
  };
  const session = new NoteSession(deps);
  const type = (body: string) => {
    editor.text = T(body);
    session.typed(editor.text);
  };
  return { editor, session, store, type };
}

for (const kept of [false, true])
  it(`a note ${kept ? "with" : "without"} a version: the other device's line stays when the app is killed before it is shown`, async () => {
    const server = noteServer();
    const client = createClient({ fetch: server.fetch });
    const other = new NoteHold(client);
    await other.open();
    await other.save(T("one\ntwo\nthree"));
    if (kept) await other.keep();
    const at = kept ? { artifactId: other.artifactId } : { draftId: other.draftId };

    const disk = memoryDisk();
    const first = phone(client, disk, new NoteHold(client, at));
    await first.session.start();
    first.editor.text = first.session.state.text;
    await other.save(T("one\ntwo\nthree from the laptop"));
    // The editor has not taken the text yet when the person types and the app goes to the background.
    first.editor.stuck = true;
    first.session.changed();
    await settle();
    first.session.typed(T("one from the phone\ntwo\nthree"));
    void first.session.flush();
    await settle();

    // Killed here. The app opens again from its file.
    const record = JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
    expect(record.text.body).toBe("one from the phone\ntwo\nthree");
    const again = phone(client, disk, NoteHold.from(client, record.state as NoteHoldState), record);
    await again.session.start();
    await settle();
    const now = [...server.drafts.values()].map((d) => d.body);
    const versions = [...server.notes.keys()].flatMap((id) => server.versions(id));
    expect([...now, ...versions].join("\n---\n")).toContain("three from the laptop");
    expect(now).toEqual(["one from the phone\ntwo\nthree from the laptop"]);
  });

it("another device's line stays when the editor couldn't take it and more is typed", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  server.note("t_1", "base");
  const n = phone(client, memoryDisk(), new NoteHold(client, { artifactId: "t_1" }));
  await n.session.start();
  n.editor.text = n.session.state.text;
  const other = new NoteHold(client, { artifactId: "t_1" });
  await other.open();
  await other.save(T("base\nother"));
  n.editor.refuse = 1;
  n.session.changed();
  await settle();
  expect(n.editor.text.body).toBe("base");
  n.type("base one more");
  await n.session.flush();
  await settle();
  expect(server.text("t_1")).toBe("base one more\nother");
  expect(n.editor.text.body).toBe("base one more\nother");
});

for (const what of ["discarded", "used", "published"] as const)
  for (const press of ["useOld", "discardOld"] as const)
    it(`an earlier draft was ${what} elsewhere, then ${press} here: the line typed before it is saved`, async () => {
      const server = noteServer();
      const client = createClient({ fetch: server.fetch });
      server.note("t_1", "base");
      const disk = memoryDisk();
      const n = phone(client, disk, new NoteHold(client, { artifactId: "t_1" }));
      await n.session.start();
      n.editor.text = n.session.state.text;
      server.oldDraft("d_old", "t_1", "base\nprivate");
      n.type("base\nunique");
      await n.session.flush();
      await settle();
      expect(n.session.state.old?.text.body).toBe("base\nprivate");
      const at = { params: { id: "d_old" }, query: { revision: 1 } };
      if (what === "discarded") await client.call("draft-discard", at);
      else if (what === "published") await client.call("draft-publish", at);
      else await client.call("draft-save", { body: { id: "d_old", ...T("base\nprivate"), revision: 1, base_version: 1, live: true } });
      await n.session[press]();
      await settle();
      expect(n.session.state).toMatchObject({ status: "saved", old: undefined });
      await n.session.leave();
      await settle();
      const lines = server.text("t_1").split("\n");
      expect(lines.filter((l) => l === "unique")).toHaveLength(1);
      expect(lines.includes("private")).toBe(what !== "discarded");
      expect(JSON.parse(disk.files.get("n1.json") ?? "null")).toMatchObject({ unsent: false });
    });

for (const how of ["an open note", "the outbox"])
  it(`${how} asks nothing more once the person signed out, and writes nothing for the next one`, async () => {
    const first = noteServer();
    const second = noteServer();
    let now = first;
    const client = createClient({ fetch: (input, init) => now.fetch(input, init) });
    first.note("t_1", "base");
    const disk = memoryDisk();
    const store = new NoteStore(disk);
    const link = (state?: unknown) => {
      const c = whileSignedIn(client, store.samePerson());
      return state ? NoteHold.from(c, state as NoteHoldState) : new NoteHold(c, { artifactId: "t_1" });
    };
    first.state.before = () => {
      first.agentPost("t_1", "base\nagent");
      void store.clear();
      now = second;
    };
    if (how === "an open note") {
      const n = phone(client, disk, link(), undefined, store);
      await n.session.start();
      n.type("base\nfirst person");
      await n.session.flush();
    } else {
      const hold = link();
      await hold.open();
      const state = hold.snapshot(T("base\nfirst person"));
      await store.put({ key: "n1", text: T("base\nfirst person"), updatedAt: 1, unsent: true, state, artifactId: "t_1" });
      await sendWaiting(store, { open: () => false, link: (r) => link(r.state), away: () => false });
    }
    await settle();
    expect(first.saves().length).toBe(1);
    expect(second.calls.map((c) => `${c.method} ${c.path}`)).toEqual([]);
    expect(disk.files.size).toBe(0);
  });

it("a second Move leaves alone what was written in the source's copy after the first one", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const [here, there] = [memoryDisk(), memoryDisk()];
  const [from, to] = [new NoteStore(here), new NoteStore(there)];
  const local = phone(client, here, undefined, undefined, from);
  await local.session.start();
  local.type("start");
  const link = (state?: unknown) => (state ? NoteHold.from(client, state as NoteHoldState) : new NoteHold(client));
  const move = (page: typeof local) =>
    moveToSource(
      "n1",
      { place: "home", onlyYou: false },
      { from, to, link: (_, state) => moveLink(link(state)), nameOf: () => "Home", settle: () => page.session.flush() },
    );

  // The new file is still being written when the person leaves the note, opens it again and writes on.
  let release = () => {};
  there.hold = new Promise((open) => (release = open));
  const first = move(local).catch((e: unknown) => e);
  await settle();
  await local.session.leave();
  const again = phone(client, here, undefined, await from.get("n1"), from);
  await again.session.start();
  again.type("start\nmore");
  await again.session.leave();
  release();
  expect(String(await first)).toContain("changed while it moved");

  // The source's copy gets a line without a connection.
  server.state.down = true;
  const record = (await to.get("n1"))!;
  const copy = phone(client, there, link(record.state), record, to);
  await copy.session.start();
  copy.type("start\nsourceUnique");
  await copy.session.leave();
  await settle();
  const file = () => JSON.parse(there.files.get("n1.json") ?? "null") as NoteRecord;
  expect(file()).toMatchObject({ unsent: true, text: { body: "start\nsourceUnique" } });

  server.state.down = false;
  const last = phone(client, here, undefined, await from.get("n1"), from);
  await last.session.start();
  await expect(move(last)).rejects.toThrow("Open it there until it says Saved");
  expect(file()).toMatchObject({ unsent: true, text: { body: "start\nsourceUnique" } });
  expect((await from.get("n1"))?.text.body).toBe("start\nmore");

  // Once that is sent, the source gets this note's words too, and the person hears where both are.
  await sendWaiting(to, { open: () => false, link: (r) => link(r.state), away: () => false });
  await expect(move(last)).rejects.toThrow("Both are together there now");
  expect(server.text("t_1").split("\n").sort()).toEqual(["more", "sourceUnique", "start"]);
  expect(file().text.body).toBe("start\nsourceUnique");
});

/** A note of this phone whose move left a copy on the source without a version, and was written in here since. */
async function halfMoved() {
  const server = noteServer();
  // The source takes the text, and never the request to keep it as a version.
  const client = createClient({
    fetch: (input, init) => (String(input).includes("/publish") ? Promise.reject(new Error("no answer")) : server.fetch(input, init)),
  });
  const [here, there] = [memoryDisk(), memoryDisk()];
  const [from, to] = [new NoteStore(here), new NoteStore(there)];
  const link = (state?: unknown, onlyYou = false) =>
    state ? NoteHold.from(client, state as NoteHoldState) : new NoteHold(client, { onlyYou });
  const move = (page: ReturnType<typeof phone>, onlyYou: boolean) =>
    moveToSource(
      "n1",
      { place: "home", onlyYou },
      { from, to, link: (at, state) => moveLink(link(state, at.onlyYou)), nameOf: () => "Home", settle: () => page.session.flush() },
    );
  const local = phone(client, here, undefined, undefined, from);
  await local.session.start();
  local.type("start");
  let release = () => {};
  there.hold = new Promise((open) => (release = open));
  const first = move(local, false).catch((e: unknown) => e);
  await settle();
  local.type("start\nmore");
  release();
  expect(String(await first)).toContain("changed while it moved");
  expect([...server.drafts.values()].map((d) => [d.body, d.artifact_id])).toEqual([["start", undefined]]);
  const texts = () => [...server.drafts.values()].map((d) => d.body);
  return { server, client, there, from, to, link, move: (onlyYou: boolean) => move(local, onlyYou), texts };
}

it("a second Move with other readers deletes nothing that was written in the source's copy and sent", async () => {
  const m = await halfMoved();
  const record = (await m.to.get("n1"))!;
  const copy = phone(m.client, m.there, m.link(record.state), record, m.to);
  await copy.session.start();
  copy.type("start\nsourceUnique");
  await copy.session.leave();
  await settle();
  expect(await m.to.get("n1")).toMatchObject({ unsent: false, text: { body: "start\nsourceUnique" } });

  await expect(m.move(true)).rejects.toThrow("already put this note on Home");
  expect(m.texts()).toEqual(["start\nsourceUnique"]);
  expect((await m.to.get("n1"))?.text.body).toBe("start\nsourceUnique");
  expect((await m.from.get("n1"))?.text.body).toBe("start\nmore");

  // As chosen first, it goes on: both texts are there.
  await expect(m.move(false)).rejects.toThrow("Both are together there now");
  expect(m.texts().join().split("\n").sort()).toEqual(["more", "sourceUnique", "start"]);
});

it("a second Move with other readers deletes nothing that another device wrote there, also while it asks", async () => {
  for (const when of ["before", "meanwhile"]) {
    const m = await halfMoved();
    const [id] = [...m.server.drafts.keys()];
    const other = new NoteHold(m.client, { draftId: id });
    await other.open();
    const write = () => other.save(T("start\nlaptopUnique"));
    if (when === "before") await write();
    else {
      const { call } = m.client;
      m.client.call = (async (...args: Parameters<typeof call>) => {
        if (args[0] === "draft-discard") await write();
        return call(...args);
      }) as typeof call;
    }
    await expect(m.move(true)).rejects.toThrow("already put this note on Home");
    expect(m.texts()).toEqual(["start\nlaptopUnique"]);
    expect((await m.from.get("n1"))?.text.body).toBe("start\nmore");
  }
});

it("a second Move with other readers takes back what only this phone wrote", async () => {
  const m = await halfMoved();
  await m.move(true);
  expect([...m.server.drafts.values()].map((d) => [d.body, d.only_you])).toEqual([["start\nmore", true]]);
  expect(await m.from.list()).toEqual([]);
  expect((await m.to.get("n1"))?.text.body).toBe("start\nmore");
});
