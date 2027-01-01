// Pages of the phone against the rules of the real hold: the app killed between hearing of another device's text and
// showing it, a choice that is out of date, a sign-out in the middle of a save.
import { createClient } from "@cadenza/app-transport";
import { mergeNote, NoteHold, NoteWaits, whileSignedIn, type DraftText, type NoteHoldState } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { expect, it } from "vitest";
import { memoryDisk } from "../../test/noteDisk";
import { sourceAuth } from "../sourceAuth";
import type { SourceToken } from "../sourceStore";
import { moveToSource, type MoveLink } from "./move";
import { sendWaiting } from "./outbox";
import { phoneNoteRows } from "./rows";
import { NoteSession } from "./session";
import type { SessionDeps } from "./sessionState";
import { NoteStore, type NoteRecord } from "./store";

const T = (body: string): DraftText => ({ title: "T", body, files: [] });
const settle = async () => {
  for (let i = 0; i < 10; i++) await new Promise((r) => setTimeout(r, 0));
};

/** The hold as Move has it. */
const moveLink = (hold: NoteHold): MoveLink => hold;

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

it("a picture both devices added under one name stays with the other's, when this phone's save got no answer", async () => {
  const server = noteServer();
  server.note("t_1", "base");
  let offline = false;
  const client = createClient({ fetch: (...args) => (offline ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const picture = (sha256: string): DraftText => ({
    ...T("base\n\n![Picture](photo.webp)\n"),
    files: [{ name: "photo.webp", sha256, size: 1, type: "image/webp" }],
  });
  const disk = memoryDisk();
  const n = phone(client, disk, new NoteHold(client, { artifactId: "t_1" }));
  await n.session.start();
  offline = true;
  n.editor.text = picture("here");
  n.session.typed(n.editor.text);
  await n.session.flush();
  await settle();
  offline = false;
  const other = new NoteHold(client, { artifactId: "t_1" });
  await other.open();
  await other.save(picture("there"));
  await other.keep();

  // The app was closed meanwhile and goes on from its file.
  const record = JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
  expect(record).toMatchObject({ unsent: true, text: picture("here") });
  const again = phone(client, disk, NoteHold.from(client, record.state as NoteHoldState), record);
  await again.session.start();
  await again.session.flush();
  await settle();
  const [draft] = server.drafts.values();
  expect(draft?.files.map((f) => `${f.name} ${f.sha256}`).sort()).toEqual(["photo-2.webp here", "photo.webp there"]);
  for (const text of [draft?.body, again.editor.text.body]) {
    expect(text).toContain("![Picture](photo.webp)");
    expect(text).toContain("![Picture](photo-2.webp)");
  }
});

const picture = (sha256: string): DraftText => ({
  ...T("base\n\n![Picture](photo.webp)\n"),
  files: [{ name: "photo.webp", sha256, size: 1, type: "image/webp" }],
});
it.each([
  ["both devices replaced under its name: this phone's stays", picture("here"), picture("there"), picture("here")],
  ["replaced on this phone and taken out elsewhere stays in its place", picture("here"), T("base\n"), picture("here")],
  ["taken out on this phone and replaced elsewhere is back", { ...picture("old"), body: "base\n" }, picture("there"), picture("there")],
])("a picture %s, and the strip names the other's version", async (_, mine, theirs, after) => {
  const server = noteServer();
  server.note("t_1", picture("old").body);
  server.notes.get("t_1")!.versions[0]!.files = picture("old").files;
  let offline = false;
  const client = createClient({ fetch: (...args) => (offline ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const disk = memoryDisk();
  const n = phone(client, disk, new NoteHold(client, { artifactId: "t_1" }));
  await n.session.start();
  const other = new NoteHold(client, { artifactId: "t_1" });
  await other.open();
  offline = true;
  n.editor.text = mine;
  n.session.typed(n.editor.text);
  await n.session.flush();
  await settle();
  offline = false;
  await other.save(theirs);

  // The app was closed meanwhile and goes on from its file.
  const record = JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
  const again = phone(client, disk, NoteHold.from(client, record.state as NoteHoldState), record);
  await again.session.start();
  await again.session.flush();
  await settle();
  expect([...server.drafts.values()].map(({ title, body, files }) => ({ title, body, files }))).toEqual([after]);
  expect(again.editor.text).toEqual(after);
  expect(server.notes.get("t_1")?.versions[1]).toMatchObject({ body: theirs.body, files: theirs.files });
  expect(again.session.state.strip).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
});

for (const versions of ["a version is made of it", "the source makes no version of it"] as const)
  for (const first of ["the picture was replaced elsewhere", "the line was changed elsewhere"] as const)
    it(`a note sent while it was closed says once, when it opens next, that ${first}: ${versions}`, async () => {
      const line = first.startsWith("the line");
      const was = line ? T("one") : picture("old");
      const mine = line ? T("one here") : picture("here");
      const server = noteServer();
      server.note("t_1", was.body);
      server.notes.get("t_1")!.versions[0]!.files = was.files;
      const net = { offline: false, keeps: versions === "a version is made of it" };
      const client = createClient({
        fetch: (...args) =>
          net.offline || (!net.keeps && String(args[0]).includes("/publish"))
            ? Promise.reject(new TypeError("network"))
            : server.fetch(...args),
      });
      const disk = memoryDisk();
      const n = phone(client, disk, new NoteHold(client, { artifactId: "t_1" }));
      await n.session.start();
      const other = new NoteHold(client, { artifactId: "t_1" });
      await other.open();
      net.offline = true;
      n.editor.text = mine;
      n.session.typed(mine);
      await n.session.leave();
      await settle();
      net.offline = false;
      await other.save(line ? T("one there") : picture("there"));

      const record = () => JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
      const link = (r: NoteRecord, unseen = false) => {
        const hold = NoteHold.from(client, r.state as NoteHoldState);
        hold.unseen = unseen;
        return Object.assign(hold, { seen: (version?: number) => void hold.told.add(version) });
      };
      const store = new NoteStore(disk);
      expect(await sendWaiting(store, { open: () => false, link: (r) => link(r, true), away: () => false })).toBe(1);
      const open = async () => {
        const page = phone(client, disk, link(record()), record());
        page.editor.text = record().text;
        await page.session.start();
        await settle();
        const { strip } = page.session.state;
        await page.session.leave();
        await settle();
        return strip;
      };
      expect(await open()).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
      expect(await open()).toBeUndefined();
    });

it("a new note sent while it was closed, which another device had gone on from, says so until it was seen", async () => {
  const server = noteServer();
  let offline = false;
  const client = createClient({ fetch: (...args) => (offline ? Promise.reject(new TypeError("network")) : server.fetch(...args)) });
  const disk = memoryDisk();
  const n = phone(client, disk, new NoteHold(client));
  await n.session.start();
  server.state.loseAnswer = true;
  n.type("one");
  await n.session.flush();
  await settle();
  offline = true;
  n.type("one here");
  await n.session.leave();
  await settle();
  offline = false;
  const [draftId] = server.drafts.keys();
  const other = new NoteHold(client, { draftId });
  await other.open();
  await other.save(T("one there"));
  await other.keep();

  const record = () => JSON.parse(disk.files.get("n1.json") ?? "null") as NoteRecord;
  const link = (r: NoteRecord, unseen = false) => {
    const hold = NoteHold.from(client, r.state as NoteHoldState);
    hold.unseen = unseen;
    return Object.assign(hold, { seen: (version?: number) => void hold.told.add(version) });
  };
  expect(await sendWaiting(new NoteStore(disk), { open: () => false, link: (r) => link(r, true), away: () => false })).toBe(1);
  expect(server.text("t_1")).toBe("one here\none there");
  const said = [];
  for (let i = 0; i < 2; i++) {
    const page = phone(client, disk, link(record()), record());
    page.editor.text = record().text;
    await page.session.start();
    await settle();
    said.push(page.session.state.strip);
    await page.session.leave();
    await settle();
  }
  expect(said).toEqual([{ text: "Also changed on another device." }, undefined]);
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
      { from, at: () => to, link: (_, state) => moveLink(link(state)), nameOf: () => "Home", settle: () => page.session.flush() },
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
  await expect(move(last)).rejects.toThrow("so it now has both");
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
      {
        from,
        at: () => to,
        link: (at, state) => moveLink(link(state, at.onlyYou)),
        nameOf: () => "Home",
        settle: () => page.session.flush(),
      },
    );
  const local = phone(client, here, undefined, undefined, from);
  await local.session.start();
  local.type("start");
  let release = () => {};
  const held = new Promise<void>((open) => (release = open));
  const writing = new Promise<void>((begun) => {
    const { write } = there;
    there.write = async (name, text) => {
      begun();
      await held;
      await write(name, text);
    };
  });
  const first = move(local, false).catch((e: unknown) => e);
  await writing;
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
  // What talks to the source about the note goes one after another: this comes when it is sent.
  await m.to.request("n1", async () => undefined);
  expect(await m.to.get("n1")).toMatchObject({ unsent: false, text: { body: "start\nsourceUnique" } });

  await expect(m.move(true)).rejects.toThrow("already moved this note to Home");
  expect(m.texts()).toEqual(["start\nsourceUnique"]);
  expect((await m.to.get("n1"))?.text.body).toBe("start\nsourceUnique");
  expect((await m.from.get("n1"))?.text.body).toBe("start\nmore");

  // As chosen first, it goes on: both texts are there.
  await expect(m.move(false)).rejects.toThrow("so it now has both");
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
    await expect(m.move(true)).rejects.toThrow("already moved this note to Home");
    expect(m.texts()).toEqual(["start\nlaptopUnique"]);
    expect((await m.from.get("n1"))?.text.body).toBe("start\nmore");
  }
});

it("a second Move with other readers takes back what only this phone wrote", async () => {
  const m = await halfMoved();
  expect(await m.move(true)).toBeUndefined();
  expect([...m.server.drafts.values()].map((d) => [d.body, d.only_you])).toEqual([["start\nmore", true]]);
  expect(await m.from.list()).toEqual([]);
  expect((await m.to.get("n1"))?.text.body).toBe("start\nmore");
});

it("a second Move with other readers deletes nothing that another device wrote there, though this phone has the same words unsent", async () => {
  const m = await halfMoved();
  const other = new NoteHold(m.client, { draftId: [...m.server.drafts.keys()][0] });
  await other.open();
  await other.save(T("start\nmore"));
  await expect(m.move(true)).rejects.toThrow("already moved this note to Home");
  expect(m.texts()).toEqual(["start\nmore"]);
});

it("a second Move with other readers knows every text this phone sent, also one whose answer was lost", async () => {
  const m = await halfMoved();
  const { call } = m.client;
  m.client.call = (async (...args: Parameters<typeof call>) => {
    // The save that goes on from the first text arrives, and its answer is lost.
    if (args[0] === "draft-save" && (args[1] as { body: { id?: string } }).body.id) m.server.state.loseAnswer = true;
    return call(...args);
  }) as typeof call;
  await expect(m.move(false)).rejects.toThrow();
  expect(m.texts()).toEqual(["start\nmore"]);
  await m.move(true);
  expect([...m.server.drafts.values()].map((d) => [d.body, d.only_you])).toEqual([["start\nmore", true]]);
});

const MAY_BE_LEFT = "The note was sent. An earlier version may still be on Home; look there.";

/** Another device has the source keep a version just before the first try's copy is deleted. */
async function keptJustBefore() {
  const m = await halfMoved();
  const other = new NoteHold(createClient({ fetch: m.server.fetch }), { draftId: [...m.server.drafts.keys()][0] });
  await other.open();
  const { call } = m.client;
  m.client.call = (async (...args: Parameters<typeof call>) => {
    if (args[0] === "draft-discard") await other.keep();
    return call(...args);
  }) as typeof call;
  await expect(m.move(true)).rejects.toThrow("already moved this note to Home. It's still there, with the access you chose then.");
  expect(m.server.text("t_1")).toBe("start");
  expect(await m.from.list()).toHaveLength(1);
  return m;
}

it("a second Move with other readers says so when the source kept a version as the first copy was deleted", async () => {
  const m = await keptJustBefore();
  // It stays so until the person deletes it there.
  await expect(m.move(true)).rejects.toThrow("already moved this note to Home");
  m.server.notes.get("t_1")!.deleted = true;
  expect(await m.move(true)).toBe(MAY_BE_LEFT);
  expect([...m.server.drafts.values()].map((d) => [d.body, d.only_you])).toEqual([["start\nmore", true]]);
  expect(await m.from.list()).toEqual([]);
});

it("such a note moved as chosen first goes on where it is, and is not there twice", async () => {
  const m = await keptJustBefore();
  await m.move(false).catch(() => undefined);
  expect(m.server.notes.size).toBe(1);
  expect(m.server.text("t_1")).toBe("start\nmore");
});

/** The first try's copy is a version by the time it is deleted; `answer` is what the phone hears of the deletion. */
async function deletedAs(answer: (real: () => Promise<unknown>) => unknown) {
  const m = await halfMoved();
  const other = new NoteHold(createClient({ fetch: m.server.fetch }), { draftId: [...m.server.drafts.keys()][0] });
  await other.open();
  const { call } = m.client;
  const asked: string[] = [];
  m.client.call = (async (...args: Parameters<typeof call>) => {
    asked.push(args[0]);
    if (args[0] !== "draft-discard") return call(...args);
    await other.keep();
    return answer(() => call(...args));
  }) as typeof call;
  return { ...m, asked };
}

it("a second Move to an older source, which doesn't tell what is left, goes and says so", async () => {
  const m = await deletedAs(async (real) => (await real(), {}));
  expect(await m.move(true)).toBe(MAY_BE_LEFT);
  expect(m.texts()).toEqual(["start\nmore"]);
  expect(await m.from.list()).toEqual([]);
  // It asks for no log, which can be late, long or cut short.
  expect(m.asked).not.toContain("events");
});

it("a second Move whose deletion got no answer is refused, and the next one goes and says so", async () => {
  const m = await deletedAs(async (real) => {
    await real();
    throw new Error("lost reply");
  });
  await expect(m.move(true)).rejects.toThrow("lost reply");
  expect(await m.from.list()).toHaveLength(1);
  expect(await m.move(true)).toBe(MAY_BE_LEFT);
  expect(await m.from.list()).toEqual([]);
});

it("a second Move after somebody else signed in says that the first copy may still be there, also when it is cut short", async () => {
  const m = await halfMoved();
  const other = new NoteHold(createClient({ fetch: m.server.fetch }), { draftId: [...m.server.drafts.keys()][0] });
  await other.open();
  await other.keep();
  await m.to.clear();
  const second = noteServer();
  m.client.call = createClient({ fetch: second.fetch }).call;
  second.state.loseAnswer = true;
  await expect(m.move(true)).rejects.toThrow();
  expect(await m.move(true)).toBe(MAY_BE_LEFT);
  expect([...second.drafts.values()].map((d) => [d.body, d.only_you])).toEqual([["start\nmore", true]]);
  expect(m.server.text("t_1")).toBe("start");
});

it("Move sends nothing to the next account while a refreshed token is saved", async () => {
  const [from, to] = [new NoteStore(memoryDisk()), new NoteStore(memoryDisk())];
  await from.put({ key: "n1", updatedAt: 1, text: T("phonePrivate") });
  const still = to.samePerson();
  let token: SourceToken = { kind: "app", access: "first", refresh: "test", expiresAt: 1 };
  const next = noteServer();
  let [release, began] = [() => {}, () => {}];
  const waiting = new Promise<void>((r) => (began = r));
  const disk = new Promise<void>((r) => (release = r));
  const auth = sourceAuth({
    origin: "https://home.test",
    now: () => 1000,
    get: () => token,
    async save(t) {
      token = t;
      began();
      await disk;
    },
    async fetch(input, init) {
      if (String(input).endsWith("/token"))
        return new Response(JSON.stringify({ access_token: "fresh", refresh_token: "test2", expires: 900000 }));
      if (new Headers(init?.headers).get("Authorization") !== "Bearer next") throw new Error("not next");
      return next.fetch(input, init);
    },
  });
  const client = createClient({ token: auth.token, fetch: auth.fetch });
  const link = () => moveLink(new NoteHold(whileSignedIn(client, still), { onlyYou: true }));
  const moving = moveToSource(
    "n1",
    { place: "home", onlyYou: true },
    { from, at: () => to, link, settle: async () => {}, nameOf: () => "Home" },
  );
  const failed = expect(moving).rejects.toThrow("signed out");
  await waiting;
  await to.clear();
  token = { kind: "password", token: "next" };
  release();
  await failed;
  expect([...next.drafts.values()].map((d) => d.body)).toEqual([]);
});

it("a second Move to another source leaves no file of the first try at the first source", async () => {
  const m = await halfMoved();
  const work = new NoteStore(memoryDisk());
  await moveToSource(
    "n1",
    { place: "work", onlyYou: true },
    {
      from: m.from,
      at: (place) => (place === "work" ? work : m.to),
      link: (at, state) => moveLink(m.link(state, at.onlyYou)),
      nameOf: (p) => p,
      settle: async () => undefined,
    },
  );
  expect((await work.get("n1"))?.text.body).toBe("start\nmore");
  expect(m.texts()).toEqual(["start\nmore"]);
  expect(await m.to.list()).toEqual([]);
});

it("a word taken back after a save without an answer is taken back on the source too", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  server.note("t_1", "base");
  const n = phone(client, memoryDisk(), new NoteHold(client, { artifactId: "t_1" }));
  await n.session.start();
  n.type("base one");
  await n.session.flush();
  await n.store.request("n1", async () => undefined);
  server.state.loseAnswer = true;
  n.type("base one two");
  await n.session.flush();
  await n.store.request("n1", async () => undefined);
  expect(server.text("t_1")).toBe("base one two");
  n.type("base one");
  await n.session.flush();
  await n.store.request("n1", async () => undefined);
  expect(server.text("t_1")).toBe("base one");
  expect(await n.store.get("n1")).toMatchObject({ unsent: false });
});

it("a note left by another sign-in is not sent when a later launch can't read who is signed in", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const text = T("private offline line");
  const state = new NoteHold(client, { onlyYou: true }).snapshot(text);
  const disk = memoryDisk();
  await new NoteStore(disk, async () => "one").put({ key: "n1", text, unsent: true, updatedAt: 1, state });
  expect(await new NoteStore(disk, async () => "two").list()).toEqual([]);
  let busy = true;
  const again = new NoteStore(disk, async () => {
    if (!busy) return "two";
    busy = false;
    throw new Error("busy");
  });
  const link = (r: NoteRecord) => NoteHold.from(client, r.state as NoteHoldState);
  expect(await sendWaiting(again, { open: () => false, link, away: () => false })).toBe(0);
  expect([...server.drafts.values()].map((d) => d.body)).toEqual([]);
});

for (const from of ["the open note", "the outbox"])
  for (const arrived of [true, false])
    it(`the app closed while ${from} saves somebody else's note (arrived: ${arrived}) calls nothing refused, and the words are there once`, async () => {
      const server = noteServer();
      const client = createClient({ fetch: server.fetch });
      server.note("t_1", "base");
      let asked = () => {};
      const asking = new Promise<void>((r) => (asked = r));
      const cut = createClient({
        fetch: async (input, init) => {
          if (!init?.method || init.method === "GET") return server.fetch(input, init);
          if (arrived) await server.fetch(input, init);
          asked();
          return new Promise<Response>(() => undefined);
        },
      });
      const member = { handle: "long", name: "Long" };
      const disk = memoryDisk();
      const hold = new NoteHold(cut, { artifactId: "t_1", member });
      if (from === "the open note") {
        const n = phone(cut, disk, hold);
        await n.session.start();
        n.type("base\nmine");
        void n.session.flush();
      } else {
        await hold.open();
        const store = new NoteStore(disk);
        const text = T("base\nmine");
        await store.put({ key: "n1", text, updatedAt: 1, unsent: true, state: hold.snapshot(text), artifactId: "t_1" });
        void sendWaiting(store, { open: () => false, link: () => hold, away: () => false });
      }
      await asking;

      // Closed here. The app opens again from its files.
      const again = new NoteStore(memoryDisk(new Map(disk.files)));
      expect(phoneNoteRows({ home: await again.list() }, () => "Home")).toEqual([]);
      const link = (r: NoteRecord) => NoteHold.from(client, r.state as NoteHoldState);
      expect(await sendWaiting(again, { open: () => false, link, away: () => false })).toBe(1);
      expect(server.versions("t_1")).toEqual(["base", "base\nmine"]);
      expect(await again.get("n1")).toMatchObject({ unsent: false, text: { body: "base\nmine" } });
    });

it("words typed while a save of somebody else's note was on its way are there once after the app was closed", async () => {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  server.note("t_1", "base");
  let asked = () => {};
  const asking = new Promise<void>((r) => (asked = r));
  const cut = createClient({
    fetch: async (input, init) => {
      const answer = await server.fetch(input, init);
      if (!init?.method || init.method === "GET") return answer;
      asked();
      return new Promise<Response>(() => undefined);
    },
  });
  const disk = memoryDisk();
  const n = phone(cut, disk, new NoteHold(cut, { artifactId: "t_1", member: { handle: "long", name: "Long" } }));
  await n.session.start();
  n.type("base\nmine");
  void n.session.flush();
  await asking;
  n.type("base\nmine and more");
  await n.session.flush();

  const again = new NoteStore(memoryDisk(new Map(disk.files)));
  expect(phoneNoteRows({ home: await again.list() }, () => "Home")).toEqual([]);
  const link = (r: NoteRecord) => NoteHold.from(client, r.state as NoteHoldState);
  expect(await sendWaiting(again, { open: () => false, link, away: () => false })).toBe(1);
  expect(server.versions("t_1")).toEqual(["base", "base\nmine", "base\nmine and more"]);
});
