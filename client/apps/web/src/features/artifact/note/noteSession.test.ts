import { createClient } from "@cadenza/app-transport";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { keepUnsentNote, onNoteLeft, unsentNotes } from "../../../app/keptNotes.ts";
import { forgetWords, hasUnsentNotes } from "../../../app/unsentWords.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import type { NoteView } from "./noteView.ts";
import { startNote } from "./noteStart.ts";
import { sendAllUnsentNotes, sendUnsentNotes, type KeptNote } from "./noteSending.ts";
import { paper } from "./test/paper.ts";

// Counts on through the file: a page left open by a test holds the place of its editor among the tabs (Web Locks).
let ids = 0;

/** refuses: whether the server says no to a text, as it does to a title that is too long. */
function world(refuses: () => boolean = () => false) {
  const no = { status: 400, body: { error: { kind: "invalid", message: "the title is longer than 200 characters" } } };
  const server = noteServer((call) => (refuses() && call.method === "POST" && call.path === "/api/v1/drafts" ? no : undefined));
  const client = createClient({ fetch: server.fetch });
  /** Opens a page on a note, as a tab would. */
  const page = async (at: { artifactId?: string; draftId?: string; onlyYou?: boolean } = {}) => {
    const start = await startNote(client, "home", at, () => `e${++ids}`);
    const p = paper(`${start.text.title}\n${start.text.body}`);
    const views: NoteView[] = [];
    const session = new NoteSession({ scope: "home", paper: p, show: (v) => views.push(v) }, start);
    const type = (text: string) => {
      p.value = text;
      session.changed();
    };
    return { session, paper: p, views, type, start, view: () => views.at(-1)! };
  };
  return { server, client, page };
}

const settle = async () => {
  await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS);
};

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
});
afterEach(() => vi.useRealTimers());

describe("typing in a note", () => {
  it("keeps title and body through continuous typing without sending early", async () => {
    const { server, page } = world();
    const { type } = await page();
    for (let i = 1; i <= 20; i++) {
      type(`Plan ${i}\nline ${i}`);
      await vi.advanceTimersByTimeAsync(125);
      if (i % 10 === 0) expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text).toMatchObject({ title: `Plan ${i}`, body: `line ${i}` });
    }
    expect(server.saves()).toEqual([]);
    await settle();
    expect(server.saves()).toHaveLength(1);
  });

  it("saves after a pause and says Saving, then Saved", async () => {
    const { server, page } = world();
    const { type, view } = await page();
    expect(view().status).toBe("saved");
    type("Plan\nfirst line");
    expect(view().status).toBe("saving");
    expect(server.saves()).toEqual([]);
    await settle();
    expect(server.saves()).toMatchObject([{ title: "Plan", body: "first line", live: true, revision: 0 }]);
    expect(view().status).toBe("saved");
  });

  it("keeps the text in the browser until the server has it", async () => {
    const { server, page } = world();
    const { type } = await page();
    type("Plan\nfirst");
    await vi.advanceTimersByTimeAsync(300);
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text).toMatchObject({ title: "Plan", body: "first" });
    await settle();
    expect(server.saves().length).toBe(1);
    expect(hasUnsentNotes()).toBe(false);
  });

  it("says Not saved while the server is away, keeps the text, and sends it by itself later", async () => {
    const { server, page } = world();
    const { type, view } = await page();
    server.state.down = true;
    type("Plan\noffline words");
    await settle();
    expect(view().status).toBe("failed");
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body).toBe("offline words");
    server.state.down = false;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(view().status).toBe("saved");
    expect([...server.drafts.values()][0]?.body).toBe("offline words");
    expect(hasUnsentNotes()).toBe(false);
  });

  it("asks the server to keep a version on leaving, after the last letters were saved", async () => {
    const { server, page } = world();
    const { type, session } = await page();
    type("Plan\nleft at once");
    await session.leave();
    expect(server.versions("t_1")).toEqual(["left at once"]);
    expect(server.calls.at(-1)?.query.get("keep")).toBe("true");
  });

  it("hiding never keeps an untouched draft, live or private", async () => {
    const { server, page } = world();
    server.oldDraft("d_old", undefined, "private");
    const first = await page();
    first.type("Plan\nfirst");
    await first.session.flush();
    for (const draftId of ["d_old", first.session.hold.draftId]) {
      const other = await page({ draftId });
      await other.session.leave("hide");
    }
    expect(server.calls.filter((c) => c.path.endsWith("/publish"))).toEqual([]);
    expect(server.notes.size).toBe(0);
  });

  it("hiding does not keep a newer revision read from another page", async () => {
    const { server, page } = world();
    const first = await page();
    first.type("Plan\nfirst");
    await first.session.flush();
    const other = await page({ draftId: first.session.hold.draftId });
    other.type("Plan\nsecond");
    await other.session.flush();
    first.session.heard();
    await first.session.leave("hide");
    expect(first.paper.value).toContain("second");
    expect(server.notes.size).toBe(0);
  });

  it.each(["queued", "running"])("the first version leaves when a read after Saved is %s", async (readState) => {
    const { server, page } = world();
    const { session, type } = await page();
    type("Plan\nready");
    await session.flush();
    const read = Promise.withResolvers<void>();
    const refresh = session.hold.refresh.bind(session.hold);
    session.hold.refresh = async (mine) => {
      const result = await refresh(mine);
      await read.promise;
      return result;
    };
    session.heard();
    if (readState === "running") await settle();
    const leaving = session.leave("hide");
    await settle();
    expect(server.versions("t_1")).toEqual(["ready"]);
    read.resolve();
    await leaving;
    expect(session.hold.version).toBe(1);
  });

  it("hide and pagehide wait for a pending save and keep just its version", async () => {
    const { server, page } = world();
    const { session, type } = await page();
    type("Plan\npending");
    await Promise.all([session.flush(), session.leave("hide"), session.leave("hide")]);
    expect(server.versions("t_1")).toEqual(["pending"]);
  });

  it("a failed save on hide keeps the new words here and does not keep a stale version", async () => {
    const { server, page } = world();
    const { session, type } = await page();
    type("Plan\nfirst");
    await session.flush();
    type("Plan\nsecond");
    server.state.down = true;
    await session.leave("hide");
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body).toBe("second");
    expect(server.notes.size).toBe(0);
  });

  it("starts a new note as Only you when asked", async () => {
    const { server, page } = world();
    const { type, session } = await page({ onlyYou: true });
    type("Private\nwords");
    await session.leave();
    expect(server.saves()[0]?.only_you).toBe(true);
    expect(server.notes.get("t_1")?.hidden).toBe(true);
  });
});

describe("an agent's version arriving while I write", () => {
  it("comes into the editor around my unsent letters, with one save made from its version", async () => {
    const { server, page } = world();
    server.note("t_1", "a\nb\nc");
    const { type, paper: p, view, session } = await page({ artifactId: "t_1" });
    type("T\na\nb\nc");
    await settle();
    server.agentPost("t_1", "a\nb\nc\nfrom codex");
    type("T\nmine\na\nb\nc");
    await settle();
    expect(p.value).toBe("T\nmine\na\nb\nc\nfrom codex");
    expect(server.text("t_1")).toBe("mine\na\nb\nc\nfrom codex");
    expect(server.saves().at(-1)).toMatchObject({ base_version: 2 });
    expect(view()).toMatchObject({ status: "saved", strip: undefined, version: 2 });
    session.close();
  });

  it("does not send half a sentence early when the server says the note changed", async () => {
    const { server, page } = world();
    server.note("t_1", "a\nb\nc");
    const { type, paper: p, session } = await page({ artifactId: "t_1" });
    type("T\na\nb\nc");
    await settle();
    const before = server.saves().length;
    type("T\nhalf a sen\na\nb\nc");
    server.agentPost("t_1", "a\nb\nc\nfrom codex");
    session.heard();
    await vi.advanceTimersByTimeAsync(SAVE_AFTER_MS - 1);
    expect(server.saves().length).toBe(before);
    await vi.advanceTimersByTimeAsync(1);
    expect(p.value).toBe("T\nhalf a sen\na\nb\nc\nfrom codex");
    session.close();
  });

  it("comes in when the server says so, without a save when I wrote nothing", async () => {
    const { server, page } = world();
    server.note("t_1", "a");
    const { paper: p, session } = await page({ artifactId: "t_1" });
    server.agentPost("t_1", "a\nb");
    session.heard();
    await settle();
    expect(p.value).toBe("T\na\nb");
    expect(server.saves()).toEqual([]);
  });

  it("keeps my line and shows the strip when the agent changed the same line", async () => {
    const { server, page } = world();
    server.note("t_1", "a\nb");
    const { type, paper: p, view, session } = await page({ artifactId: "t_1" });
    server.agentPost("t_1", "a\nB codex");
    type("T\na\nb mine");
    await settle();
    expect(p.value).toBe("T\na\nb mine");
    expect(view().strip).toEqual({
      text: "Codex on vm-03 changed lines you were writing. Yours were kept.",
      action: "Show version 2",
      version: 2,
    });
    session.hideStrip();
    expect(view().strip).toBeUndefined();
  });

  it("merges again when I typed on before it could come in, and loses neither", async () => {
    const { server, page } = world();
    server.note("t_1", "a\nb");
    const { type, paper: p, view } = await page({ artifactId: "t_1" });
    server.agentPost("t_1", "a\nb\nagent");
    type("T\nmine\na\nb");
    p.meanwhile = "T\nmine\na\nb and more";
    await settle();
    expect(p.value).toBe("T\nmine\na\nb and more\nagent");
    // What I typed meanwhile is not saved yet: it goes with the next save.
    expect(view().status).toBe("saving");
    await settle();
    expect(server.text("t_1")).toBe("mine\na\nb and more\nagent");
    expect(view().status).toBe("saved");
  });
});

describe("leaving never loses text", () => {
  it("finds the text of a closed tab when the note opens again, and sends it", async () => {
    const { server, page } = world();
    server.note("t_1", "a");
    const first = await page({ artifactId: "t_1" });
    server.state.down = true;
    first.type("T\na\nwritten before the tab closed");
    first.session.close();
    expect(hasUnsentNotes()).toBe(true);
    // The server is still away: the page shows the kept text all the same.
    const again = await page({ artifactId: "t_1" });
    expect(again.paper.value).toBe("T\na\nwritten before the tab closed");
    expect(again.view().status).not.toBe("saved");
    server.state.down = false;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(server.text("t_1")).toBe("a\nwritten before the tab closed");
    expect(again.view().status).toBe("saved");
    expect(hasUnsentNotes()).toBe(false);
  });

  it("merges the kept text with what an agent added while the tab was closed", async () => {
    const { server, page } = world();
    server.note("t_1", "a");
    const first = await page({ artifactId: "t_1" });
    first.type("T\na");
    await settle();
    server.state.down = true;
    first.type("T\nmine\na");
    first.session.close();
    server.state.down = false;
    server.agentPost("t_1", "a\nagent");
    const again = await page({ artifactId: "t_1" });
    await settle();
    expect(again.paper.value).toBe("T\nmine\na\nagent");
    expect(server.text("t_1")).toBe("mine\na\nagent");
  });

  it("sends a new note that never reached the server when the app starts again", async () => {
    const { server, client, page } = world();
    const first = await page();
    server.state.down = true;
    first.type("Idea\nwritten offline");
    first.session.close();
    expect(await sendUnsentNotes(client, "home")).toBe(1);
    server.state.down = false;
    expect(await sendUnsentNotes(client, "home")).toBe(0);
    expect(server.versions("t_1")).toEqual(["written offline"]);
    expect(hasUnsentNotes()).toBe(false);
    // Once only.
    await sendUnsentNotes(client, "home");
    expect(server.saves().length).toBe(1);
  });

  it("tells the app when it closes with text the server has not got, and says nothing when all is saved", async () => {
    const { server, page } = world();
    const left = vi.fn();
    const off = onNoteLeft(left);
    const saved = await page();
    saved.type("Plan\nsaved words");
    await settle();
    saved.session.close();
    await settle();
    expect(left).not.toHaveBeenCalled();
    const { session, type } = await page();
    server.state.down = true;
    type("Other\noffline words");
    await settle();
    session.close();
    await settle();
    expect(left).toHaveBeenCalledTimes(1);
    off();
  });

  it("names a new note the server refuses, once, and New note opens it again to be changed", async () => {
    let refuses = true;
    const { client, page } = world(() => refuses);
    const first = await page();
    first.type("A title that is too long\nshort text");
    await settle();
    expect(first.view().status).toBe("failed");
    first.session.close();
    // The browser is opened again: the text still waits, and the person hears of it.
    const said: string[] = [];
    expect(await sendUnsentNotes(client, "home", undefined, (m) => said.push(m))).toBe(1);
    await sendUnsentNotes(client, "home", undefined, (m) => said.push(m));
    expect(said).toEqual(["“A title that is too long” is not saved: the server refused it. Open New note to change it."]);
    const again = await page();
    expect(again.paper.value).toBe("A title that is too long\nshort text");
    refuses = false;
    again.type("A title\nshort text");
    await settle();
    expect(again.view().status).toBe("saved");
    expect(hasUnsentNotes()).toBe(false);
  });

  it("opens the refused note also when New note is the first page, while the app is still sending what was kept", async () => {
    // Tabs hold a text's place with a lock; a second asker gets none while it is held.
    const held = new Set<string>();
    const request = async (name: string, _: unknown, run: (lock: object | null) => Promise<void> | void) => {
      if (held.has(name)) return run(null);
      held.add(name);
      await run({});
      held.delete(name);
    };
    vi.stubGlobal("navigator", { ...navigator, locks: { request } });
    const { client, page } = world(() => true);
    const first = await page();
    first.type("A title that is too long\nshort text");
    await settle();
    first.session.close();
    const starting = sendUnsentNotes(client, "home");
    const again = await page();
    await starting;
    vi.unstubAllGlobals();
    expect(again.paper.value).toBe("A title that is too long\nshort text");
  });

  it("opens an empty new note while an earlier one only waits for the server", async () => {
    const { server, client, page } = world();
    const first = await page();
    server.state.down = true;
    first.type("Idea\nwritten offline");
    first.session.close();
    const said: string[] = [];
    await sendUnsentNotes(client, "home", undefined, (m) => said.push(m));
    expect(said).toEqual([]);
    expect((await page()).paper.value).toBe("\n");
    expect(hasUnsentNotes()).toBe(true);
  });

  it("keeps the text of another source apart", async () => {
    const { server, client, page } = world();
    const first = await page();
    server.state.down = true;
    first.type("Idea\nfor home");
    first.session.close();
    server.state.down = false;
    expect(await sendUnsentNotes(client, "other")).toBe(0);
    expect(server.saves()).toEqual([]);
    expect(hasUnsentNotes()).toBe(true);
  });

  it("keeps both tabs' words when the same note is written in two tabs", async () => {
    const { server, page } = world();
    server.note("t_1", "a\nb");
    const one = await page({ artifactId: "t_1" });
    const two = await page({ artifactId: "t_1" });
    one.type("T\none\na\nb");
    two.type("T\na\nb\ntwo");
    await settle();
    await settle();
    expect(server.text("t_1")).toBe("one\na\nb\ntwo");
    one.session.heard();
    two.session.heard();
    await settle();
    expect(one.paper.value).toBe("T\none\na\nb\ntwo");
    expect(two.paper.value).toBe("T\none\na\nb\ntwo");
  });

  it("stores what is typed at once when the tab is hidden or closed", async () => {
    const { server, page } = world();
    const { type, session } = await page();
    server.state.down = true;
    type("Plan\njust typed");
    session.store();
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body).toBe("just typed");
  });
});

describe("a draft from before notes saved themselves", () => {
  it("makes typing wait and saves nothing until the person chose", async () => {
    const { server, page } = world();
    server.note("t_1", "v1", "v2");
    server.oldDraft("d_old", "t_1", "v1 and private");
    const { paper: p, view, session } = await page({ artifactId: "t_1" });
    expect(p.value).toBe("T\nv2");
    expect(p.readOnly).toBe(true);
    expect(view().old?.text.body).toBe("v1 and private");
    await session.useOld();
    expect(p.readOnly).toBe(false);
    expect(p.value).toBe("T\nv1 and private");
    expect(view().old).toBeUndefined();
    expect(server.drafts.get("d_old")).toMatchObject({ live: true, body: "v1 and private" });
  });

  it("goes on from the latest version after Discard", async () => {
    const { server, page } = world();
    server.note("t_1", "v1", "v2");
    server.oldDraft("d_old", "t_1", "private");
    const { paper: p, view, session, type } = await page({ artifactId: "t_1" });
    await session.discardOld();
    expect(p.readOnly).toBe(false);
    expect(view().old).toBeUndefined();
    expect(server.drafts.size).toBe(0);
    type("T\nv2\nmore");
    await settle();
    expect(server.text("t_1")).toBe("v2\nmore");
  });
});

describe("nothing is lost between the browser, the editor and the server", () => {
  it("opens over plain HTTP, where browsers have no randomUUID", async () => {
    const { client } = world();
    vi.stubGlobal("crypto", { getRandomValues: crypto.getRandomValues.bind(crypto) });
    try {
      await expect(startNote(client, "home", {})).resolves.toHaveProperty("editor");
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it("knows the canvas once the server kept its first version", async () => {
    const { page, server } = world();
    const tab = await page();
    tab.type("T\na");
    await settle();
    server.idle();
    tab.session.heard();
    await settle();
    expect(tab.view()).toMatchObject({ artifactId: "t_1", version: 1 });
  });

  it("stops asking an editor that refuses a version though nothing was typed, and tries again later", async () => {
    const { page, server } = world();
    server.note("t_1", "a");
    const tab = await page({ artifactId: "t_1" });
    const apply = tab.paper.apply;
    let asked = 0;
    tab.paper.apply = () => {
      asked++;
      return Promise.resolve(false);
    };
    server.agentPost("t_1", "a\nadded");
    tab.session.heard();
    await settle();
    expect(asked).toBe(1);
    expect(tab.view().status).toBe("failed");
    tab.paper.apply = apply;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(tab.paper.value).toBe("T\na\nadded");
    expect(server.text("t_1")).toBe("a\nadded");
    expect(tab.view().status).toBe("saved");
  });

  it("saves my line and the other's when the page closes while it reads the other's", async () => {
    const { page, server } = world();
    server.note("t_1", "base");
    const tab = await page({ artifactId: "t_1" });
    server.agentPost("t_1", "base\nother");
    const refresh = tab.session.hold.refresh.bind(tab.session.hold);
    let leave: Promise<void> | undefined;
    tab.session.hold.refresh = async (t) => {
      const result = await refresh(t);
      tab.type("T\nme\nbase");
      leave = tab.session.leave();
      tab.session.close();
      return result;
    };
    tab.session.heard();
    await settle();
    await leave;
    expect(server.text("t_1")).toBe("me\nbase\nother");
  });

  it("has the text in the browser while it is on its way", async () => {
    const { page, server } = world();
    const tab = await page();
    tab.type("T\nunsaved");
    let stored = false;
    server.state.before = () => {
      stored = hasUnsentNotes();
    };
    await tab.session.flush();
    expect(stored).toBe(true);
    expect(hasUnsentNotes()).toBe(false);
  });

  it("looks at news that came while it was saving", async () => {
    const { page, server } = world();
    server.note("t_1", "a");
    const tab = await page({ artifactId: "t_1" });
    const save = tab.session.hold.save.bind(tab.session.hold);
    tab.session.hold.save = async (t) => {
      const result = await save(t);
      server.idle();
      server.agentPost("t_1", "new");
      tab.session.heard();
      return result;
    };
    tab.type("T\nlocal");
    await settle();
    await settle();
    expect(tab.paper.value).toBe("T\nnew");
  });

  it("neither stores nor sends once the kept text was forgotten: signed out in another tab", async () => {
    const { page, server } = world();
    const tab = await page();
    server.state.down = true;
    tab.type("T\nmine alone");
    await settle();
    expect(hasUnsentNotes()).toBe(true);
    forgetWords();
    server.state.down = false;
    const before = server.calls.length;
    tab.type("T\nmine alone, and more");
    await settle();
    void tab.session.leave();
    tab.session.close();
    await settle();
    expect(hasUnsentNotes()).toBe(false);
    expect(server.calls.length).toBe(before);
  });

  it("forgets one source's text only, and a page opened afterwards keeps its text again", async () => {
    const { page } = world();
    keepUnsentNote("other", { scope: "a.example", note: "a:t_9", kept: {}, at: 1 });
    const tab = await page();
    tab.type("T\nhome");
    tab.session.store();
    forgetWords("a.example");
    expect(unsentNotes("a.example")).toEqual([]);
    expect(unsentNotes("home").length).toBe(1);
    tab.type("T\nhome still");
    tab.session.store();
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body).toBe("home still");
  });
});

it("sends every source's text at start, but nothing to a source that would publish it", async () => {
  const servers = ["new.example", "old.example"].map((id) => {
    const features = id === "new.example" ? ["notes"] : ["editing"];
    const server = noteServer((c) => (c.path === "/api/v1/version" ? { body: { server: "0", features } } : undefined));
    return { id, server, client: createClient({ fetch: server.fetch }) };
  });
  const home = world();
  for (const { id, client } of [{ id: "home", client: home.client }, ...servers]) {
    const start = await startNote(client, id, {}, () => `e-${id}`);
    const tab = new NoteSession({ scope: id, paper: paper(`Idea\nfor ${id}`), show: () => undefined }, start);
    tab.changed();
    tab.store();
    start.release();
  }
  await sendAllUnsentNotes(home.client, {
    getState: () => ({ sources: servers.map(({ id }) => ({ source: { id } })) }),
    scope: (id) => servers.find((s) => s.id === id),
  });
  expect(home.server.saves().map((s) => s.body)).toEqual(["for home"]);
  expect(servers.map((s) => s.server.saves().map((x) => x.body))).toEqual([["for new.example"], []]);
  expect(unsentNotes("old.example").length).toBe(1);
});

describe("one note in two tabs", () => {
  /** Two tabs on one note, which has no version yet or one. */
  const twoTabs = async (kept: boolean) => {
    const w = world();
    let at: { artifactId?: string; draftId?: string } = { artifactId: "t_1" };
    if (kept) w.server.note("t_1", "a\nb");
    const one = await w.page(kept ? at : {});
    if (!kept) {
      one.type("T\na\nb");
      await settle();
      at = { draftId: one.session.hold.draftId };
    }
    const two = await w.page(at);
    return { ...w, one, two };
  };

  for (const kept of [false, true]) {
    const which = kept ? "with a version" : "without a version";

    it(`${which}: keeps the other tab's words when I start on the same line while they come in`, async () => {
      const { server, one, two } = await twoTabs(kept);
      two.type("T\na from two\nb");
      await settle();
      one.paper.meanwhile = "T\na from one\nb";
      one.session.heard();
      await settle();
      await settle();
      expect(one.paper.value).toBe("T\na from one\na from two\nb");
      expect(server.text("t_1") || [...server.drafts.values()][0]?.body).toBe("a from one\na from two\nb");
    });

    it(`${which}: loses no word and ends with one text, whatever the order`, async () => {
      for (let seed = 1; seed <= 40; seed++) {
        const { server, one, two } = await twoTabs(kept);
        let n = seed;
        const random = (below: number) => (n = (n * 48271) % 2147483647) % below;
        const tabs = [one, two];
        const words: string[] = [];
        const edited = (text: string) => {
          const lines = text.split("\n");
          const word = `w${seed}x${words.length}`;
          words.push(word);
          lines[1 + random(lines.length - 1)] += ` ${word}`;
          return lines.join("\n");
        };
        for (let step = 0; step < 30; step++) {
          const tab = tabs[random(2)]!;
          const what = random(4);
          if (what === 0) tab.type(edited(tab.paper.value));
          else if (what === 1) await vi.advanceTimersByTimeAsync(random(SAVE_AFTER_MS));
          else if (what === 2) tab.session.heard();
          // Typed just as something comes in.
          else {
            tab.paper.meanwhile = edited(tab.paper.value);
            tab.session.heard();
            await vi.advanceTimersByTimeAsync(0);
            const waits = tab.paper.meanwhile;
            tab.paper.meanwhile = undefined;
            if (waits) tab.type(waits);
          }
        }
        for (let i = 0; i < 4; i++) {
          await settle();
          tabs.forEach((t) => t.session.heard());
        }
        await settle();
        expect(one.paper.value, `seed ${seed}`).toBe(two.paper.value);
        // Whole words: w1x1 is not in w1x10.
        const all = new Set([one.paper.value, ...[...server.notes.keys()].flatMap(server.versions)].join("\n").split(/\s+/));
        expect(
          words.filter((w) => !all.has(w)),
          `seed ${seed}`,
        ).toEqual([]);
        for (const t of tabs) t.session.close();
      }
    });
  }

  it("gives a deleted note with the other tab's words that the editor doesn't show yet", async () => {
    const { server, one, two } = await twoTabs(false);
    two.type("T\na\nb\nfrom two");
    await settle();
    // Somebody types in tab one, and its editor takes no other text meanwhile.
    one.paper.value = "T\na from one\nb";
    one.paper.apply = () => Promise.resolve(false);
    one.session.heard();
    await vi.advanceTimersByTimeAsync(10);
    expect(one.paper.value).toBe("T\na from one\nb");
    const gone = await one.session.deleteNew();
    expect(server.drafts.size).toBe(0);
    expect(gone?.text).toMatchObject({ title: "T", body: "a from one\nb\nfrom two" });
    two.session.close();
  });

  it("looks again by itself when what the other tab saved could not be read", async () => {
    let away = false;
    const server = noteServer((call) => (away && call.method === "GET" ? { status: 502, body: {} } : undefined));
    const client = createClient({ fetch: server.fetch });
    server.note("t_1", "a");
    const start = await startNote(client, "home", { artifactId: "t_1" }, () => "e1");
    const p = paper("T\na");
    const session = new NoteSession({ scope: "home", paper: p, show: () => undefined }, start);
    server.agentPost("t_1", "a\nnew");
    away = true;
    session.heard();
    await settle();
    expect(p.value).toBe("T\na");
    away = false;
    await vi.advanceTimersByTimeAsync(5_000);
    expect(p.value).toBe("T\na\nnew");
  });

  it("says that the note was deleted elsewhere, and no more once it is back", async () => {
    const { server, one } = await twoTabs(true);
    server.notes.get("t_1")!.deleted = true;
    one.session.heard();
    await settle();
    expect(String(one.view().error)).toContain("deleted somewhere else");
    server.notes.get("t_1")!.deleted = false;
    one.session.heard();
    await settle();
    expect(one.view().error).toBeUndefined();
    expect(one.paper.value).toBe("T\na\nb");
  });
});

it("names the agent's version when the clash is with what I typed while it came in", async () => {
  const { server, page } = world();
  server.note("t_1", "base");
  const n = await page({ artifactId: "t_1" });
  server.agentPost("t_1", "agent");
  n.paper.meanwhile = "T\nmine";
  n.session.heard();
  await settle();
  await settle();
  expect(n.paper.value).toBe("T\nmine");
  expect(n.view().strip?.version).toBe(2);
});

it("loses no word when an older app published a new note and this page never heard of it: they go on for the person only", async () => {
  const { server, page, client } = world();
  const n = await page();
  n.type("T\nbase");
  await settle();
  const id = n.session.hold.draftId!;
  await client.call("draft-publish", { params: { id }, query: { revision: 1 } });
  n.type("T\ncontinued");
  await settle();
  expect([...server.drafts.values()]).toMatchObject([{ body: "continued", only_you: true }]);
  expect(server.versions("t_1")).toEqual(["base"]);
});

it("keeps an older app's words when I type on in the same line while my save meets them", async () => {
  const { server, page } = world();
  const one = await page();
  one.type("T\na\nb");
  await settle();
  const d = [...server.drafts.values()][0]!;
  Object.assign(d, { body: "a old app\nb", revision: d.revision + 1, live: false });
  one.type("T\na mine\nb");
  one.paper.meanwhile = "T\na mine more\nb";
  await settle();
  await settle();
  expect(one.paper.value).toContain("a mine more");
  expect(one.paper.value).toContain("a old app");
});

describe("a choice about an earlier draft that is gone by then", () => {
  const elsewhere = {
    discarded: (id: string) => ({ name: "draft-discard" as const, id }),
    used: (id: string) => ({ name: "draft-save" as const, id }),
    published: (id: string) => ({ name: "draft-publish" as const, id }),
  };

  for (const [what, how] of Object.entries(elsewhere))
    for (const press of ["useOld", "discardOld"] as const)
      it(`${what} elsewhere, then ${press} here: the line typed before it is saved`, async () => {
        const { server, client, page } = world();
        server.note("t_1", "base");
        const n = await page({ artifactId: "t_1" });
        server.oldDraft("d_old", "t_1", "base\nprivate");
        n.type("T\nbase\nunique");
        await settle();
        expect(n.view().old?.text.body).toBe("base\nprivate");
        const { name, id } = how("d_old");
        if (name === "draft-discard") await client.call(name, { params: { id }, query: { revision: 1 } });
        else if (name === "draft-publish") await client.call(name, { params: { id }, query: { revision: 1 } });
        else
          await client.call(name, {
            body: { id, title: "T", body: "base\nprivate", files: [], revision: 1, base_version: 1, live: true },
          });
        await n.session[press]().catch(() => undefined);
        await settle();
        expect(n.view()).toMatchObject({ status: "saved", old: undefined });
        void n.session.leave();
        n.session.close();
        await settle();
        const lines = server.text("t_1").split("\n");
        expect(lines.filter((l) => l === "unique")).toHaveLength(1);
        expect(lines.includes("private")).toBe(what !== "discarded");
        expect(hasUnsentNotes()).toBe(false);
      });

  it("keeps the line in the browser when the save after the choice fails, and typing goes on", async () => {
    const { server, client, page } = world();
    server.note("t_1", "base");
    const n = await page({ artifactId: "t_1" });
    server.oldDraft("d_old", "t_1", "private");
    n.type("T\nbase\nunique");
    await settle();
    await client.call("draft-discard", { params: { id: "d_old" }, query: { revision: 1 } });
    let saves = 0;
    server.state.before = () => {
      saves++;
      // The choice's own save is refused; the network goes before the next one.
      server.state.before = () => {
        throw new TypeError("network");
      };
    };
    await n.session.useOld().catch(() => undefined);
    expect(saves).toBe(1);
    expect(n.paper.readOnly).toBe(false);
    expect(unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body).toBe("base\nunique");
  });
});
