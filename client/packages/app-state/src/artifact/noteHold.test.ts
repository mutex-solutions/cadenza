import { createClient } from "@cadenza/app-transport";
import { describe, expect, it } from "vitest";
import { noteServer } from "../test/noteServer.ts";
import { NoteHold } from "./noteHold.ts";
import { NoteWaits } from "./noteHoldState.ts";

const note = (body: string, title = "T") => ({ title, body, files: [] });
const madeUp: unknown = expect.stringMatching(/^d_[a-z2-7]{26}$/);

function world() {
  const server = noteServer();
  const client = createClient({ fetch: server.fetch });
  const hold = (at: ConstructorParameters<typeof NoteHold>[1] = {}) => new NoteHold(client, at);
  /** An editor on t_1, which has the given versions. */
  const open = async (...versions: string[]) => {
    server.note("t_1", ...versions);
    const h = hold({ artifactId: "t_1" });
    await h.open();
    return h;
  };
  return { server, client, hold, open };
}

describe("saving a note", () => {
  it("sends a new note with an id of its own, revision 0 and live, then goes on by revision", async () => {
    const { server, hold } = world();
    const h = hold();
    expect(await h.open()).toEqual({ text: note("", ""), version: 0 });
    await h.save(note("one"));
    await h.save(note("two"));
    expect(server.saves()).toEqual([
      { new_id: madeUp, ...note("one"), revision: 0, base_version: 0, live: true },
      { id: server.saves()[0]?.new_id, ...note("two"), revision: 1, base_version: 0, live: true },
    ]);
  });

  it("keeps the line of an app from before notes under mine when both changed the same line of a new note", async () => {
    const { server, client, hold } = world();
    const here = hold();
    await here.open();
    await here.save(note("first"));
    const [id] = [...server.drafts.keys()];
    // The older app saves with the revision it read, and knows nothing of live.
    await client.call("draft-save", { body: { id, title: "T", body: "from the phone", files: [], revision: 1 } });
    const out = await here.save(note("from this browser"));
    expect(out.text.body).toBe("from this browser\nfrom the phone");
    expect([...server.drafts.values()][0]?.body).toBe("from this browser\nfrom the phone");
  });

  it("says a new note is only yours on its first save, when asked to", async () => {
    const { server, hold } = world();
    const h = hold({ onlyYou: true });
    await h.save(note("one"));
    await h.save(note("two"));
    expect(server.saves().map((s) => s.only_you)).toEqual([true, undefined]);
    await h.keep();
    expect(server.notes.get("t_1")?.hidden).toBe(true);
  });

  it("saves into a note without a draft from the version shown", async () => {
    const { server, open } = world();
    const h = await open("v1", "v2");
    expect(h.version).toBe(2);
    await h.save(note("mine"));
    expect(server.saves()[0]).toEqual({
      new_id: madeUp,
      artifact_id: "t_1",
      ...note("mine"),
      revision: 0,
      base_version: 2,
      base_title: "T",
      live: true,
    });
    await h.save(note("mine 2"));
    expect(server.saves()[1]).toMatchObject({ id: server.saves()[0]?.new_id, revision: 1 });
    expect(server.text("t_1")).toBe("mine 2");
  });

  it("opens a note whose draft holds more than its latest version at the draft's text", async () => {
    const { server, hold, open } = world();
    const first = await open("v1");
    await first.save(note("typed since"));
    const second = hold({ artifactId: "t_1" });
    expect((await second.open()).text.body).toBe("typed since");
    await second.save(note("typed since, more"));
    expect(server.saves().at(-1)).toMatchObject({ revision: 1, base_version: 1 });
  });

  it("uses the same id on every try of a first save, and takes over the draft when a lost answer had arrived", async () => {
    const { server, hold } = world();
    const h = hold();
    server.state.loseAnswer = true;
    await expect(h.save(note("one"))).rejects.toThrow();
    expect(await h.save(note("one, two"))).toEqual({ text: note("one, two"), strip: undefined });
    expect(server.drafts.size).toBe(1);
    expect([...server.drafts.values()][0]?.body).toBe("one, two");
    expect(new Set(server.saves().map((s) => s.new_id ?? s.id)).size).toBe(1);
  });

  it("takes a save that arrived without its answer for its own, also after the page was closed", async () => {
    const { server, client, open } = world();
    const h = await open("a");
    server.state.loseAnswer = true;
    await expect(h.save(note("a\nx"))).rejects.toThrow();
    const later = NoteHold.from(client, JSON.parse(JSON.stringify(h.snapshot())) as ReturnType<NoteHold["snapshot"]>);
    expect(await later.save(note("a\nx y"))).toEqual({ text: note("a\nx y"), strip: undefined });
    expect(server.text("t_1")).toBe("a\nx y");
  });

  it("knows a text that is still on its way when the state is stored then, and takes it for its own after a restart", async () => {
    const { server, client, open } = world();
    const h = await open("a");
    let stored: ReturnType<NoteHold["snapshot"]> | undefined;
    // The app writes its file while the save is under way, and is closed before the answer.
    server.state.before = () => (stored = JSON.parse(JSON.stringify(h.snapshot(note("a\nx y")))) as typeof stored);
    await h.save(note("a\nx"));
    expect(stored?.unanswered).toEqual(note("a\nx"));
    const later = NoteHold.from(client, stored!);
    expect(await later.save(note("a\nx y"))).toEqual({ text: note("a\nx y"), strip: undefined });
  });

  it("stores the text that goes out next as one that may have arrived", async () => {
    const { server, client, hold } = world();
    const h = hold();
    await h.save(note("a"));
    const stored = h.snapshot(note("a\nx"));
    await h.save(note("a\nx"));
    const later = NoteHold.from(client, stored);
    // Mine is longer by now: the server's text is not another person's.
    expect(await later.save(note("a\nx y"))).toEqual({ text: note("a\nx y"), strip: undefined });
    expect([...server.drafts.values()][0]?.body).toBe("a\nx y");
  });

  it("throws what merging can't solve, and saves on the next call", async () => {
    const { server, hold } = world();
    const h = hold();
    server.state.down = true;
    await expect(h.save(note("one"))).rejects.toThrow();
    server.state.down = false;
    await h.save(note("one"));
    expect([...server.drafts.values()][0]?.body).toBe("one");
  });
});

describe("a note without a version", () => {
  it("can still be made Only you before its first save, not after", async () => {
    const { server, hold } = world();
    const h = hold();
    expect(h.startOnlyYou(true)).toBe(true);
    await h.save(note("one"));
    expect(server.saves()[0]?.only_you).toBe(true);
    expect(h.startOnlyYou(false)).toBe(false);
  });

  it("is deleted with its draft, and what is typed after is another note", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("one"));
    expect(await h.deleteNew()).toBe(true);
    expect(server.drafts.size).toBe(0);
    await h.save(note("two"));
    expect(server.saves()[1]?.new_id).not.toBe(server.saves()[0]?.new_id);
  });

  it("is deleted also when its first save arrived without an answer, and not when it got a version since", async () => {
    const { server, client, hold } = world();
    for (const kept of [false, true]) {
      const h = hold();
      server.state.loseAnswer = true;
      await expect(h.save(note("one"))).rejects.toThrow();
      if (kept) server.idle();
      const later = NoteHold.from(client, h.snapshot());
      expect(await later.deleteNew()).toBe(!kept);
      expect(server.drafts.size).toBe(kept ? 1 : 0);
    }
  });

  it("is not deleted this way once it has a version", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("one"));
    await h.keep();
    expect(await h.deleteNew()).toBe(false);
    expect(server.drafts.size).toBe(1);
  });
});

describe("a save that is refused", () => {
  it("brings in an agent's lines, keeps mine, and saves the merge from the agent's version", async () => {
    const { server, open } = world();
    const h = await open("a\nb\nc");
    await h.save(note("a\nb\nc"));
    await h.keep();
    expect(server.agentPost("t_1", "a\nb\nc\nfrom codex")).toBe(true);
    const out = await h.save(note("mine\na\nb\nc"));
    expect(out).toEqual({ text: note("mine\na\nb\nc\nfrom codex"), strip: undefined });
    expect(server.text("t_1")).toBe("mine\na\nb\nc\nfrom codex");
    expect(server.saves().at(-1)).toMatchObject({ revision: 2, base_version: 2 });
    expect(h.version).toBe(2);
  });

  it("keeps my line where the agent changed the same one, and names the agent's version in the strip", async () => {
    const { server, open } = world();
    const h = await open("a\nb\nc");
    await h.save(note("a\nb\nc"));
    server.agentPost("t_1", "a\nB by codex\nc");
    const out = await h.save(note("a\nb mine\nc"));
    expect(out.text.body).toBe("a\nb mine\nc");
    expect(out.strip).toEqual({
      text: "Codex on vm-03 changed lines you were writing. Yours were kept.",
      action: "Show version 2",
      version: 2,
    });
    expect(server.versions("t_1")).toEqual(["a\nb\nc", "a\nB by codex\nc"]);
  });

  it("merges with what another device saved; the other text was kept as a version first", async () => {
    const { server, hold, open } = world();
    const here = await open("a\nb\nc");
    const there = hold({ artifactId: "t_1" });
    await there.open();
    await there.save(note("a\nb\nc\nthere"));
    const out = await here.save(note("here\na\nb\nc"));
    expect(out.text.body).toBe("here\na\nb\nc\nthere");
    expect(out.strip).toBeUndefined();
    expect(server.versions("t_1")).toEqual(["a\nb\nc", "a\nb\nc\nthere"]);
    // The other device hears of it the same way.
    expect((await there.save(note("a\nb\nc\nthere!"))).text.body).toBe("here\na\nb\nc\nthere!");
  });

  it("says so when another device changed the same line", async () => {
    const { hold, open } = world();
    const here = await open("a");
    const there = hold({ artifactId: "t_1" });
    await there.open();
    await there.save(note("a there"));
    const out = await here.save(note("a here"));
    expect(out.text.body).toBe("a here");
    expect(out.strip).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
  });

  it("writes nothing more when the merge is the server's text", async () => {
    const { server, open } = world();
    const h = await open("a");
    await h.save(note("a"));
    server.agentPost("t_1", "a\nb");
    const before = server.saves().length;
    // The same text again, e.g. a retry: nothing of mine is new.
    const out = await h.save(note("a"));
    expect(out.text.body).toBe("a\nb");
    expect(server.saves().length).toBe(before + 1);
    expect(server.text("t_1")).toBe("a\nb");
  });

  it("merges text written offline against the text it started from, also after the page was closed", async () => {
    const { server, client, open } = world();
    const h = await open("a\nb");
    await h.save(note("a\nb"));
    const stored = JSON.parse(JSON.stringify(h.snapshot())) as ReturnType<NoteHold["snapshot"]>;
    server.agentPost("t_1", "a\nb\nagent");
    const later = NoteHold.from(client, stored);
    const out = await later.save(note("offline\na\nb"));
    expect(out.text.body).toBe("offline\na\nb\nagent");
    expect(server.text("t_1")).toBe("offline\na\nb\nagent");
  });

  it("starts a new draft of the note when its draft is gone, from the latest version", async () => {
    const { server, open } = world();
    const h = await open("v1");
    await h.save(note("mine"));
    // An older app published and deleted the draft.
    server.drafts.clear();
    server.note("t_1", "v1", "mine", "published elsewhere\nmine");
    const out = await h.save(note("mine\nmore"));
    expect(out.text.body).toBe("published elsewhere\nmine\nmore");
    expect(server.saves().at(-1)).toMatchObject({ artifact_id: "t_1", revision: 0, base_version: 3 });
  });

  it("makes the text a new note when the note was deleted", async () => {
    const { server, open } = world();
    const h = await open("v1");
    await h.save(note("mine"));
    server.drafts.clear();
    server.notes.get("t_1")!.deleted = true;
    await h.save(note("mine, still"));
    const last = server.saves().at(-1);
    expect(last).toMatchObject({ new_id: madeUp, revision: 0, base_version: 0, body: "mine, still" });
    expect(last?.artifact_id).toBeUndefined();
    expect(h.artifactId).toBeUndefined();
  });
});

describe("a note without a title", () => {
  it("opens without one: the name the server took from its first line is not shown as a title", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("## Aaa first line\nmore", ""));
    await h.keep();
    expect(server.notes.get("t_1")?.versions[0]?.title).toBe("Aaa first line");
    const elsewhere = hold({ artifactId: "t_1" });
    expect((await elsewhere.open()).text).toEqual(note("## Aaa first line\nmore", ""));
  });

  it("gets none from an agent's version that kept the borrowed name", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("milk\neggs", ""));
    await h.keep();
    server.agentPost("t_1", "bread\nmilk\neggs");
    expect((await h.refresh(note("milk\neggs", ""))).text).toEqual(note("bread\nmilk\neggs", ""));
  });

  it("keeps a title that is really its own, also one that says the same as the first line", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("Plan\nmore", "Plan"));
    await h.keep();
    server.agentPost("t_1", "Plan\nmore\nagent");
    expect((await h.refresh(note("Plan\nmore", "Plan"))).text.title).toBe("Plan");
    server.note("t_2", "text");
    expect((await hold({ artifactId: "t_2" }).open()).text.title).toBe("T");
  });
});

describe("a title that is also the first line", () => {
  it("stays when the owner deletes that line on another device", async () => {
    const { server, hold } = world();
    const elsewhere = hold();
    await elsewhere.save(note("Plan\nmilk", "Plan"));
    await elsewhere.keep();
    const here = hold({ artifactId: "t_1" });
    const { text } = await here.open();
    expect(text).toEqual(note("Plan\nmilk", ""));
    await elsewhere.save(note("milk", "Plan"));
    await elsewhere.keep();
    const out = await here.refresh(text);
    expect(out.text).toEqual(note("milk", "Plan"));
    await here.save({ ...out.text, body: "milk\neggs" });
    expect([...server.drafts.values()][0]).toMatchObject({ title: "Plan", body: "milk\neggs" });
  });
});

describe("a save without an answer", () => {
  it("is no longer looked for once the editor went on from a newer text", async () => {
    const { server, client, open } = world();
    const h = await open("one");
    // It never arrived, and meanwhile the other tab wrote.
    const state = h.sending(note("one"));
    const other = new NoteHold(client, { artifactId: "t_1" });
    await other.open();
    await other.save(note("one two"));
    const here = NoteHold.from(client, state);
    const { text } = await here.save(note("one"));
    expect(text.body).toBe("one two");
    await here.show({ text: () => note("one"), apply: () => Promise.resolve(true) });
    // The other tab takes its word back: its text only looks like the save of before.
    await other.save(note("one"));
    expect((await here.refresh(text)).text.body).toBe("one");
    expect(server.text("t_1")).toBe("one");
  });
});

describe("hearing of a change", () => {
  it("learns the canvas of a new note the server kept by itself, and takes an agent's version of it", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("one"));
    server.idle();
    expect((await h.refresh(note("one"))).text.body).toBe("one");
    expect(h.artifactId).toBe("t_1");
    expect(h.version).toBe(1);
    server.agentPost("t_1", "one\ntwo");
    expect((await h.refresh(note("one"))).text.body).toBe("one\ntwo");
  });

  it("writes nothing when the text on the server is this editor's", async () => {
    const { server, open } = world();
    const h = await open("a");
    await h.save(note("a b"));
    const before = server.calls.length;
    expect(await h.refresh(note("a b c"))).toEqual({ text: note("a b c") });
    expect(server.saves().length).toBe(1);
    expect(server.calls.length).toBe(before + 1);
  });

  it("gives the agent's version to an editor that wrote nothing, without a save", async () => {
    const { server, open } = world();
    const h = await open("a");
    server.agentPost("t_1", "a\nb");
    expect((await h.refresh(note("a"))).text.body).toBe("a\nb");
    expect(server.saves()).toEqual([]);
    expect(h.version).toBe(2);
    // The next save starts from it.
    await h.save(note("a\nb\nc"));
    expect(server.saves()[0]).toMatchObject({ base_version: 2, revision: 0 });
  });

  it("merges unsent letters with the agent's version and saves once", async () => {
    const { server, open } = world();
    const h = await open("a\nb");
    await h.save(note("a\nb"));
    server.agentPost("t_1", "a\nb\nagent");
    const out = await h.refresh(note("a mine\nb"));
    expect(out.text.body).toBe("a mine\nb\nagent");
    expect(server.saves().length).toBe(2);
    expect(server.saves()[1]).toMatchObject({ base_version: 2, body: "a mine\nb\nagent" });
  });
});

describe("a note without a version, open in two places", () => {
  /** Two editors on one new note that says "a", "b". */
  const twoOf = async () => {
    const w = world();
    const one = w.hold();
    await one.open();
    await one.save(note("a\nb"));
    const two = w.hold({ draftId: one.draftId });
    await two.open();
    return { ...w, one, two, id: one.draftId ?? "" };
  };

  it("brings in what the other place saved, and writes nothing", async () => {
    const { server, one, two } = await twoOf();
    await two.save(note("a\nb two"));
    const saves = server.saves().length;
    expect((await one.refresh(note("a\nb"))).text).toEqual(note("a\nb two"));
    one.shown();
    expect(server.saves().length).toBe(saves);
    // It goes on from there: the next save is not refused, so no version is made of every change.
    await one.save(note("a one\nb two"));
    expect(server.notes.size).toBe(0);
    expect([...server.drafts.values()][0]?.body).toBe("a one\nb two");
  });

  it("knows its events by the draft until it has a canvas, also while the first save has no answer yet", async () => {
    const { server, hold } = world();
    const h = hold();
    const other = hold();
    server.state.loseAnswer = true;
    await expect(h.save(note("one"))).rejects.toThrow();
    const [ref] = server.drafts.keys();
    expect(h.isAbout({ ref })).toBe(true);
    expect(other.isAbout({ ref })).toBe(false);
    expect(h.isAbout({ ref: "d_other", thread: "t_9" })).toBe(false);
    expect(h.isAbout({ thread: "t_9" })).toBe(false);
    expect(h.isAbout({ ref, thread: "t_1" })).toBe(true);
    expect(h.artifactId).toBe("t_1");
    expect(h.isAbout({ ref: "p_1", thread: "t_1" })).toBe(true);
    expect(h.isAbout({ ref, thread: "t_2" })).toBe(false);
  });

  it("goes on in the canvas an older app published it to, not in a second one", async () => {
    const { server, client, one, id } = await twoOf();
    await client.call("draft-publish", { params: { id }, query: { revision: 1 } });
    // What the event of the Publish says.
    expect(one.isAbout({ ref: id, thread: "t_1" })).toBe(true);
    await one.save(note("a one\nb"));
    expect(server.text("t_1")).toBe("a one\nb");
    expect(server.notes.size).toBe(1);
  });
});

describe("keeping a version on leaving", () => {
  it("asks with keep=true and the draft's revision, and the draft stays", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.save(note("one"));
    await h.keep();
    const call = server.calls.at(-1);
    expect(call?.path).toMatch(/^\/api\/v1\/drafts\/d_[a-z2-7]+\/publish$/);
    expect(call?.query.toString()).toBe("revision=1&keep=true");
    expect(h.artifactId).toBe("t_1");
    expect(h.version).toBe(1);
    expect(server.drafts.size).toBe(1);
    await h.save(note("two"));
    expect(server.saves().at(-1)).toMatchObject({ revision: 1, base_version: 1 });
  });

  it("asks nothing before the first save, and never throws", async () => {
    const { server, hold } = world();
    const h = hold();
    await h.keep();
    expect(server.calls).toEqual([]);
    await h.save(note("one"));
    server.state.down = true;
    await expect(h.keep()).resolves.toBeUndefined();
  });
});

describe("a draft from before notes saved themselves", () => {
  it("opens one that was never published with its text, and its first save makes it live", async () => {
    const { server, hold } = world();
    server.oldDraft("d_old", undefined, "private");
    const h = hold({ draftId: "d_old" });
    expect(await h.open()).toEqual({ text: note("private"), version: 0 });
    await h.save(note("private, more"));
    expect(server.saves()[0]).toEqual({ id: "d_old", ...note("private, more"), revision: 1, base_version: 0, live: true });
    await h.keep();
    expect(server.notes.get("t_1")?.hidden).toBe(true);
  });

  it("shows the note at its latest version and saves nothing until the person chose", async () => {
    const { server, open } = world();
    server.note("t_1", "v1", "v2");
    server.oldDraft("d_old", "t_1", "v1 and private");
    const h = await open("v1", "v2");
    expect(h.old?.text.body).toBe("v1 and private");
    await expect(h.save(note("typed"))).rejects.toBeInstanceOf(NoteWaits);
    await h.keep();
    expect(server.saves()).toEqual([]);
    expect(server.drafts.get("d_old")?.live).toBe(false);
  });

  it("goes on with its text on Use this text, made from the latest version", async () => {
    const { server, hold } = world();
    server.note("t_1", "v1", "v2");
    server.oldDraft("d_old", "t_1", "v1 and private");
    const h = hold({ artifactId: "t_1" });
    expect((await h.open()).text.body).toBe("v2");
    expect((await h.useOld()).body).toBe("v1 and private");
    expect(server.saves()).toEqual([{ id: "d_old", ...note("v1 and private"), revision: 1, base_version: 2, live: true }]);
    expect(h.old).toBeUndefined();
    await h.keep();
    expect(server.versions("t_1")).toEqual(["v1", "v2", "v1 and private"]);
  });

  it("deletes it on Discard, and the note is written on from its latest version", async () => {
    const { server, hold } = world();
    server.note("t_1", "v1", "v2");
    server.oldDraft("d_old", "t_1", "private");
    const h = hold({ artifactId: "t_1" });
    await h.open();
    await h.discardOld();
    expect(server.drafts.size).toBe(0);
    await h.save(note("v2\nmore"));
    expect(server.saves()[0]).toMatchObject({ artifact_id: "t_1", revision: 0, base_version: 2 });
  });

  it("stops saving when an older app's draft appears while the note is open, and keeps what was typed", async () => {
    const { server, open } = world();
    const h = await open("a\nb");
    server.note("t_1", "a\nb", "a\nb\nc");
    server.oldDraft("d_old", "t_1", "a\nb\nc\nprivate");
    const refused = await h.save(note("mine\na\nb")).catch((e: unknown) => e);
    expect(refused).toBeInstanceOf(NoteWaits);
    expect((refused as NoteWaits).text?.body).toBe("mine\na\nb\nc");
    expect(h.old?.text.body).toBe("a\nb\nc\nprivate");
    expect((await h.useOld(note("mine\na\nb\nc"))).body).toBe("mine\na\nb\nc\nprivate");
    expect(server.text("t_1")).toBe("mine\na\nb\nc\nprivate");
  });
});

describe("two editors and an agent in any order", () => {
  it("never loses a line somebody wrote: it is in the text now or in a kept version", async () => {
    let seed = 11;
    const next = (n: number) => (seed = (seed * 1103515245 + 12345) & 0x7fffffff) % n;
    for (let run = 0; run < 40; run++) {
      const { server, hold } = world();
      server.note("t_1", "start");
      const editors = [hold({ artifactId: "t_1" }), hold({ artifactId: "t_1" })];
      const texts = ["", ""];
      for (const [i, e] of editors.entries()) texts[i] = (await e.open()).text.body;
      const written: string[] = [];
      for (let step = 0; step < 25; step++) {
        const who = next(4);
        if (who < 2) {
          const line = `e${who}-${run}-${step}`;
          written.push(line);
          const mine = next(2) ? `${texts[who]}\n${line}` : `${line}\n${texts[who]}`;
          texts[who] = (await editors[who]!.save(note(mine))).text.body;
        } else if (who === 2) {
          const line = `agent-${run}-${step}`;
          if (server.agentPost("t_1", `${server.text("t_1")}\n${line}`)) written.push(line);
        } else server.idle();
      }
      for (const [i, e] of editors.entries()) texts[i] = (await e.refresh(note(texts[i]!))).text.body;
      const everywhere = [server.text("t_1"), ...server.versions("t_1")].join("\n").split("\n");
      for (const line of written) expect(everywhere).toContain(line);
      expect(texts[1]).toBe(server.text("t_1"));
    }
  });
});

describe("text never becomes readable for more than the person chose", () => {
  it("opens an old address of a note with versions as the note, so private text saved by an older app waits for the choice", async () => {
    const { server, hold } = world();
    server.note("t_1", "published");
    server.oldDraft("d_old", "t_1", "private");
    const h = hold({ draftId: "d_old" });
    expect((await h.open()).text.body).toBe("published");
    expect(h.old?.text.body).toBe("private");
    await expect(h.save(note("published, more"))).rejects.toBeInstanceOf(NoteWaits);
    await h.keep();
    expect(server.versions("t_1")).toEqual(["published"]);
    expect(server.saves()).toEqual([]);
  });

  it("never takes private text an older app saved between two answers for the note's own", async () => {
    let turned = false;
    const server = noteServer((c) => {
      if (!turned && c.method === "GET" && c.path.endsWith("/drafts/d_one")) {
        turned = true;
        Object.assign(server.drafts.get("d_one")!, { live: false, revision: 3, body: "private" });
      }
      return undefined;
    });
    server.note("t_1", "public");
    server.oldDraft("d_one", "t_1", "live");
    Object.assign(server.drafts.get("d_one")!, { live: true, revision: 2 });
    const h = new NoteHold(createClient({ fetch: server.fetch }), { artifactId: "t_1" });
    expect((await h.open()).text.body).toBe("public");
    expect(h.old?.text.body).toBe("private");
  });

  it("starts the text of a deleted note again as Only you", async () => {
    const { server, open } = world();
    const h = await open("private");
    Object.assign(server.notes.get("t_1")!, { hidden: true, deleted: true });
    await h.save(note("private still"));
    await h.keep();
    expect(server.notes.get("t_2")?.hidden).toBe(true);
    expect(h.artifactId).toBe("t_2");
  });

  it("does not say a new note became Only you when its first save is already on its way", async () => {
    const { server, hold } = world();
    const h = hold();
    const saving = h.save(note("first"));
    expect(h.startOnlyYou(true)).toBe(false);
    await saving;
    expect(server.saves()[0]?.only_you).toBeUndefined();
  });
});

describe("the other side's lines survive a save that fails halfway", () => {
  /** A note where an agent added a line, and the save that brings it in finds no network. */
  async function halfway() {
    let posts = 0;
    const server = noteServer((c) => {
      if (c.path.endsWith("/drafts") && c.method === "POST" && ++posts === 2) throw new TypeError("network");
      return undefined;
    });
    const client = createClient({ fetch: server.fetch });
    server.note("t_1", "a");
    const h = new NoteHold(client, { artifactId: "t_1" });
    await h.open();
    server.agentPost("t_1", "a\nagent");
    await expect(h.save(note("me\na"))).rejects.toThrow();
    return { server, client, h };
  }

  it("on the next try", async () => {
    const { server, h } = await halfway();
    expect((await h.save(note("me, more\na"))).text.body).toBe("me, more\na\nagent");
    expect(server.text("t_1")).toBe("me, more\na\nagent");
    h.shown();
    // Shown by now: taking the line out is the person's choice.
    await h.save(note("me, more\na"));
    expect(server.text("t_1")).toBe("me, more\na");
  });

  it("after a restart in between", async () => {
    const { server, client, h } = await halfway();
    const later = NoteHold.from(client, JSON.parse(JSON.stringify(h.snapshot())) as ReturnType<NoteHold["snapshot"]>);
    await later.save(note("me\na"));
    expect(server.text("t_1")).toBe("me\na\nagent");
  });

  it("when the editor says it could not show them yet", async () => {
    const { server, open } = world();
    const h = await open("a");
    server.agentPost("t_1", "a\nagent");
    await h.refresh(note("a"));
    await h.show({ text: () => note("a"), apply: () => Promise.resolve(false) });
    await h.save(note("me\na"));
    expect(server.text("t_1")).toBe("me\na\nagent");
  });

  it("when the first save of a new note arrived without an answer and an agent wrote on", async () => {
    const { server, hold } = world();
    const h = hold();
    server.state.loseAnswer = true;
    await expect(h.save(note("one"))).rejects.toThrow();
    server.idle();
    server.agentPost("t_1", "one\nagent");
    expect((await h.save(note("me\none"))).text.body).toBe("me\none\nagent");
  });
});

describe("a rename in another tab", () => {
  it("stays when only the text was changed here, and the editor takes the new name", async () => {
    const { server, open } = world();
    const h = await open("body");
    server.notes.get("t_1")!.versions[0]!.title = "Renamed";
    expect((await h.save(note("new body"))).text).toEqual(note("new body", "Renamed"));
  });

  it("gives way to a title typed here", async () => {
    const { server, open } = world();
    const h = await open("body");
    server.notes.get("t_1")!.versions[0]!.title = "Renamed";
    expect((await h.save(note("body", "Mine"))).text.title).toBe("Mine");
  });

  it("is not taken for a title by a note that has none", async () => {
    const { server, hold } = world();
    const first = hold();
    await first.save(note("milk\neggs", ""));
    await first.keep();
    server.drafts.clear();
    const h = hold({ artifactId: "t_1" });
    await h.open();
    expect((await h.save(note("milk\neggs\nbread", ""))).text.title).toBe("");
  });
});

describe("a choice about an earlier draft that is out of date", () => {
  async function waiting() {
    const w = world();
    w.server.note("t_1", "shown");
    w.server.oldDraft("d_old", "t_1", "mine");
    const h = w.hold({ artifactId: "t_1" });
    await h.open();
    return { ...w, h };
  }

  it("shows the version an agent added since and asks again; the same press then works", async () => {
    const { server, h } = await waiting();
    server.agentPost("t_1", "shown\nunseen");
    const refused = await h.useOld(note("shown")).catch((e: unknown) => e);
    expect(refused).toBeInstanceOf(NoteWaits);
    expect((refused as NoteWaits).text?.body).toBe("shown\nunseen");
    expect(h.version).toBe(2);
    expect(h.old?.text.body).toBe("mine");
    expect(server.drafts.get("d_old")?.live).toBe(false);
    expect((await h.useOld()).body).toBe("mine");
    expect(server.saves().at(-1)).toMatchObject({ base_version: 2 });
  });

  it("does not discard text the older app saved since it was shown", async () => {
    const { server, h } = await waiting();
    Object.assign(server.drafts.get("d_old")!, { body: "mine, more", revision: 2 });
    await expect(h.discardOld()).rejects.toBeInstanceOf(NoteWaits);
    expect(h.old?.text.body).toBe("mine, more");
    await h.discardOld();
    expect(server.drafts.size).toBe(0);
  });

  it("goes on when the choice had arrived without its answer", async () => {
    const { server, h } = await waiting();
    server.state.loseAnswer = true;
    await expect(h.useOld()).rejects.toThrow();
    expect(h.old).toBeTruthy();
    expect((await h.useOld()).body).toBe("mine");
    expect(h.old).toBeUndefined();
  });
});

describe("what the editor doesn't show yet of the other side's text", () => {
  it("stays when the page is opened again and that very line is changed", async () => {
    const { client, hold } = world();
    const a = hold();
    await a.save(note("base"));
    const b = hold({ draftId: a.draftId });
    await b.open();
    await b.save(note("other"));
    await a.refresh(note("base"));
    const later = NoteHold.from(client, JSON.parse(JSON.stringify(a.snapshot())) as ReturnType<NoteHold["snapshot"]>);
    expect((await later.save(note("mine"))).text.body).toBe("mine\nother");
  });

  it("stays when the note is read a second time", async () => {
    const { server, open, hold } = world();
    const a = await open("one");
    const b = hold({ artifactId: "t_1" });
    await b.open();
    await b.save(note("one from b"));
    await a.refresh(note("one"));
    await a.open(note("one from b"));
    await a.save(note("one from a"));
    expect(server.text("t_1")).toBe("one from a\none from b");
  });

  it("is no reason to miss newer news: a save with nothing to write reads the note", async () => {
    const { server, open } = world();
    const h = await open("base");
    await h.save(note("a"));
    server.idle();
    server.agentPost("t_1", "a\nagent");
    await h.refresh(note("a"));
    server.agentPost("t_1", "a\nagent\nagent again");
    expect((await h.save(note("a"))).text.body).toBe("a\nagent\nagent again");
  });
});

describe("a refused save", () => {
  it("keeps the line another device saved after the refusal and before the note was read again", async () => {
    const { server, hold } = world();
    server.note("t_1", "base");
    const b = hold({ artifactId: "t_1" });
    await b.open();
    const fetch: typeof globalThis.fetch = async (input, init) => {
      const response = await server.fetch(input, init);
      if (response.status === 409) await b.save(note("second"));
      return response;
    };
    const a = new NoteHold(createClient({ fetch }), { artifactId: "t_1" });
    await a.open();
    await b.save(note("first"));
    await a.save(note("mine"));
    expect([server.text("t_1"), ...server.versions("t_1")].flatMap((t) => t.split("\n"))).toContain("second");
  });

  it("offers no version to look at where the note has none", async () => {
    const { client, hold } = world();
    const h = hold();
    await h.save(note("base"));
    await client.call("draft-save", { body: { id: h.draftId, ...note("old"), revision: 1 } });
    const { strip } = await h.save(note("mine"));
    expect(strip).toBeTruthy();
    expect(strip?.action).toBeUndefined();
  });

  it("says that words saved here were replaced, and which version has them, also when that version is heard of first", async () => {
    const { server, open, hold } = world();
    const a = await open("alpha");
    const b = hold({ artifactId: "t_1" });
    await b.open();
    await a.save(note("alpha from a"));
    server.idle();
    await a.refresh(note("alpha from a"));
    await b.save(note("alpha from b"));
    const out = await a.refresh(note("alpha from a"));
    expect(out.text.body).toBe("alpha from b");
    expect(server.versions("t_1")[1]).toBe("alpha from a");
    expect(out.strip).toMatchObject({ version: 2, action: "Show version 2" });
  });

  it("says nothing when somebody who saw the words here changes them later", async () => {
    const { server, open, hold } = world();
    const a = await open("alpha");
    await a.save(note("alpha from a"));
    server.idle();
    const b = hold({ artifactId: "t_1" });
    await b.open();
    server.state.clock += 10 * 60_000;
    await b.save(note("alpha from b"));
    const out = await a.refresh(note("alpha from a"));
    expect(out.text.body).toBe("alpha from b");
    expect(out.strip).toBeUndefined();
  });

  it("makes a new note of a first save that got no answer, when the canvas it became was deleted", async () => {
    const { server, hold } = world();
    const h = hold();
    server.state.loseAnswer = true;
    await expect(h.save(note("one"))).rejects.toThrow();
    server.idle();
    server.notes.get("t_1")!.deleted = true;
    await h.save(note("one\ntwo"));
    expect(server.saves().at(-1)).toMatchObject({ body: "one\ntwo", only_you: true });
    expect(h.artifactId).toBeUndefined();
  });

  it("never merges from a text that got no answer: words typed before the answer was lost stay", async () => {
    const { server, hold } = world();
    const h = hold();
    server.state.loseAnswer = true;
    await expect(h.save(note("one mine"))).rejects.toThrow();
    server.idle();
    const [id] = server.drafts.keys();
    const other = hold({ draftId: id });
    await other.open();
    await other.save(note("one other"));
    const { text } = await h.save(note("one mine"));
    const words = [text.body, ...server.versions("t_1")].join("\n").split(/\s+/);
    expect(words).toEqual(expect.arrayContaining(["mine", "other"]));
    expect(text.body.split(/\s+/)).toEqual(expect.arrayContaining(["mine", "other"]));
  });
});

it("a line whose save got no answer is there once, after an agent wrote under it and more was typed", async () => {
  const { server, hold } = world();
  server.note("t_1", "base");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note("base\nunique"))).rejects.toThrow();
  server.idle();
  server.agentPost("t_1", "base\nunique\nagent");
  const { text } = await h.save(note("base\nunique\nlocal"));
  expect(text.body).toBe("base\nunique\nlocal\nagent");
  expect(server.text("t_1")).toBe(text.body);
});

it("a choice goes on from what was typed last, not from an earlier save that got no answer", async () => {
  const { server, hold } = world();
  server.note("t_1", "base");
  const h = hold({ artifactId: "t_1" });
  await h.open();
  server.state.loseAnswer = true;
  await expect(h.save(note("base\none"))).rejects.toThrow();
  server.idle();
  const [id, d] = [...server.drafts][0]!;
  Object.assign(d, { body: "private", revision: d.revision + 1, live: false });
  await expect(h.save(note("base\none\ntwo"))).rejects.toBeInstanceOf(NoteWaits);
  server.drafts.delete(id);
  expect((await h.useOld(note("base\none\ntwo"))).body).toBe("base\none\ntwo");
});
