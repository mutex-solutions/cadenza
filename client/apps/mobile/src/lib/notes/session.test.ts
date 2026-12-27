import { describe, expect, it } from "vitest";
import { MEMBER_SAVE_AFTER_MS, retryDelay, type NoteSaved } from "@cadenza/app-state";
import type { NoteRecord } from "./store";
import { LOOK_AGAIN_MS, NOTE_IDLE_MS, SAFE_WAIT_MS } from "./timing";
import { Away, Closed, diskOf, fakeLink, gate, Gone, open, settle, T, Waits } from "./session.fake";

it.each(["local", "own", "shared"])("keeps a %s note on disk through continuous typing without sending early", async (kind) => {
  const link = kind === "local" ? undefined : fakeLink();
  if (link && kind === "shared") link.owner = { handle: "lee", name: "Lee" };
  const n = open({ link });
  await n.session.start();
  for (let i = 1; i <= 30; i++) {
    n.type(T("Plan", "a".repeat(i)));
    for (const timer of [...n.timers]) {
      timer.ms -= 100;
      if (timer.ms <= 0 && n.timers.includes(timer)) await n.pause(timer.ms);
    }
    if (i % 10 === 0) expect((await n.file())?.text.body.length ?? 0).toBeGreaterThan(i - 10);
  }
  expect(link?.saved ?? []).toEqual([]);
  if (link) {
    await n.session.leave();
    await settle();
    expect(link.saved).toEqual([T("Plan", "a".repeat(30))]);
  }
});

describe("somebody else's note", () => {
  const theirs = () => Object.assign(fakeLink({ text: T("Plan", "one") }), { artifactId: "art1", owner: { handle: "long", name: "Long" } });

  it("is on the phone after a pause, and goes out as a version only after a longer one", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    expect(n.session.state.owner).toEqual(link.owner);
    n.type(T("Plan", "one two"));
    await n.pause();
    expect(await n.file()).toMatchObject({ text: T("Plan", "one two"), unsent: true });
    expect(n.session.state.status).toBe("onPhone");
    expect(link.saved).toEqual([]);
    await n.pause(MEMBER_SAVE_AFTER_MS);
    expect(link.saved).toEqual([T("Plan", "one two")]);
    expect(n.session.state.status).toBe("saved");
  });

  it("goes out at once when you leave it", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "last"));
    await n.session.leave();
    await settle();
    expect(link.saved).toEqual([T("Plan", "last")]);
  });

  it("another's version meanwhile doesn't make yours go out early", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one two"));
    await n.pause();
    n.session.changed();
    await settle();
    expect(link.saved).toEqual([]);
  });

  it("that is closed to you keeps on this phone what was not sent, and says so", async () => {
    const link = theirs();
    link.answer = async () => {
      throw new Closed("Long no longer shares this with you.");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "my words"));
    await n.pause(MEMBER_SAVE_AFTER_MS);
    expect(n.session.state).toMatchObject({ closed: true, status: "onPhone", error: "Long no longer shares this with you." });
    expect(await n.file()).toMatchObject({ text: T("Plan", "my words"), unsent: true, closed: true });
  });

  /** The app starts again with room on its disk, and the source refuses still. */
  const refusedAgain = async (record: NoteRecord | undefined) => {
    const link = theirs();
    link.answer = async () => {
      throw new Closed("closed");
    };
    const n = open({ link, record, resumed: true });
    await n.session.start();
    expect(link.saved).toEqual([]);
    expect(await n.file()).toMatchObject({ closed: true, unsent: true, text: T("Plan", "mine") });
  };

  it("keeps the words when the disk fills as a save is refused, and the next start hears of it again", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    link.answer = async () => {
      n.disk.write = async () => {
        throw new Error("full");
      };
      throw new Closed("closed");
    };
    n.type(T("Plan", "mine"));
    await n.pause(MEMBER_SAVE_AFTER_MS);
    expect(n.session.state.closed).toBe(true);
    expect(await n.file()).toMatchObject({ unsent: true, text: T("Plan", "mine") });
    await refusedAgain(await n.file());
  });

  it("keeps the words when the disk fills as a permission check refuses them, and the next start hears of it again", async () => {
    const link = theirs();
    const record = { key: "n1", text: T("Plan", "mine"), updatedAt: 5, unsent: true, state: {}, artifactId: "art1" };
    const n = open({ link, record, resumed: true });
    Object.assign(link, {
      checkAccess: async () => {
        n.disk.write = async () => {
          throw new Error("full");
        };
        throw new Closed("closed");
      },
    });
    await n.session.start();
    expect(link.saved).toEqual([]);
    expect(n.session.state.closed).toBe(true);
    await refusedAgain(await n.file());
  });

  it("respects an outbox refusal received while the editor was opening", async () => {
    const record = { key: "n1", text: T("Plan", "mine"), updatedAt: 5, unsent: true, state: {}, artifactId: "art1" };
    const link = theirs();
    const n = open({ link, record, resumed: true });
    const answer = gate();
    const sending = n.store.request(record.key, async () => {
      await answer.wait;
      await n.store.put({ ...record, closed: true });
    });
    const opening = n.session.start();
    answer.open();
    await sending;
    await opening;
    expect(link.saved).toEqual([]);
    expect(n.session.state.closed).toBe(true);
  });

  it("that is closed to you with nothing unsent leaves none of it on the phone", async () => {
    const link = theirs();
    const record: NoteRecord = { key: "n1", text: T("Plan", "one"), updatedAt: 5, unsent: false, state: {}, artifactId: "art1" };
    link.answer = async () => {
      throw new Closed("closed");
    };
    const n = open({ link, record, resumed: true });
    await n.session.start();
    expect(n.session.state.closed).toBe(true);
    expect(await n.file()).toBeUndefined();
    await n.session.leave();
    expect(await n.file()).toBeUndefined();
  });
});

describe("a note on a source", () => {
  it("is written to the phone after a pause and then sent", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    n.type(T("Shopping", "milk"));
    expect(n.session.state.status).toBe("saving");
    expect(await n.file()).toBeUndefined();
    await n.pause();
    expect(link.saved).toEqual([T("Shopping", "milk")]);
    expect(n.session.state).toMatchObject({ status: "saved", artifactId: "art1" });
    expect(await n.file()).toMatchObject({ text: T("Shopping", "milk"), unsent: false, artifactId: "art1" });
  });

  it("is on the phone, with how to go on, before the source answers", async () => {
    const link = fakeLink();
    let answer = (_: NoteSaved) => {};
    link.answer = () => new Promise((r) => (answer = r));
    const n = open({ link });
    await n.session.start();
    n.type(T("Killed", "in the middle"));
    await n.pause();
    // The app is closed here: the save never answers.
    expect(await n.file()).toMatchObject({ text: T("Killed", "in the middle"), unsent: true, state: { newId: "new1" } });
    answer({ text: T("Killed", "in the middle") });
  });

  it("goes out once after the app was closed in the middle", async () => {
    const record: NoteRecord = { key: "n1", text: T("Killed", "in the middle"), updatedAt: 5, unsent: true, state: { newId: "new1" } };
    const link = fakeLink();
    link.answer = async (mine) => {
      link.artifactId = "art1";
      return { text: mine };
    };
    const n = open({ link, record, resumed: true });
    const states: string[] = [];
    await n.session.start();
    states.push(n.session.state.status);
    expect(link.calls).toEqual(["save"]);
    expect(n.session.state).toMatchObject({ loaded: true, text: record.text, status: "saved" });
    expect(await n.file()).toMatchObject({ unsent: false, artifactId: "art1" });
  });

  it("says Saved on this phone without a connection and sends when the source is back", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Offline", "text"));
    await n.pause();
    expect(n.session.state.status).toBe("onPhone");
    expect(await n.file()).toMatchObject({ unsent: true });
    link.answer = undefined;
    n.session.retry();
    await settle();
    expect(n.session.state.status).toBe("saved");
    expect(link.saved).toEqual([T("Offline", "text")]);
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("says Not saved when the source refuses, and keeps the text on the phone", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Error("Text is too long.");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Long"));
    await n.pause();
    expect(n.session.state).toMatchObject({ status: "failed", error: "Text is too long." });
    expect(await n.file()).toMatchObject({ text: T("Long"), unsent: true });
  });

  it("brings an agent's version in around what is on the page and shows the strip", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one\ntwo");
    const strip = { text: "Codex changed lines you were writing. Yours were kept.", action: "Show version 8", version: 8 };
    link.answer = async () => ({ text: T("Plan", "one\ntwo\nthree"), strip });
    n.session.changed();
    await settle();
    expect(link.calls).toEqual(["open", "refresh"]);
    expect(n.editor.text).toEqual(T("Plan", "one\ntwo\nthree"));
    expect(n.session.state).toMatchObject({ status: "saved", strip, text: T("Plan", "one\ntwo\nthree") });
  });

  it("loses no line when the person types on while the other version arrives", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one mine\ntwo"));
    // The source has an agent's line at the top by then, and the person types a line while the answer is on its way.
    link.answer = async (mine) => {
      n.type(T("Plan", "one mine\ntwo\nfour"));
      return { text: { ...mine, body: "zero\none mine\ntwo" } };
    };
    await n.pause();
    expect(n.editor.text.body).toBe("zero\none mine\ntwo\nfour");
    expect(n.session.state.strip).toBeUndefined();
    link.answer = undefined;
    await n.pause();
    expect(link.saved.at(-1)?.body).toBe("zero\none mine\ntwo\nfour");
    expect(n.session.state.status).toBe("saved");
  });

  it("says so when a line typed meanwhile is one the other version changed too", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    link.version = 8;
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one\ntwo mine"));
    link.answer = async () => {
      n.type(T("Plan", "one typed on\ntwo mine"));
      return { text: T("Plan", "one theirs\ntwo mine") };
    };
    await n.pause();
    expect(n.editor.text.body).toBe("one typed on\ntwo mine");
    expect(n.session.state.strip).toMatchObject({ version: 8 });
  });

  it("keeps a line of another device that no version holds under mine, when both changed it", async () => {
    const link = fakeLink({ text: T("Plan", "one\ntwo") });
    const n = open({ link });
    await n.session.start();
    link.answer = async () => {
      n.type(T("Plan", "one typed on\ntwo"));
      return { text: T("Plan", "one theirs\ntwo"), unkept: true };
    };
    n.session.changed();
    await settle();
    expect(n.editor.text.body).toBe("one typed on\none theirs\ntwo");
    expect(n.session.state.strip).toBeUndefined();
  });

  it("looks again by itself when what another device wrote could not be read", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one");
    link.answer = async () => {
      throw new Away();
    };
    n.session.changed();
    await settle();
    link.answer = async () => ({ text: T("Plan", "one theirs") });
    await n.pause(LOOK_AGAIN_MS);
    expect(n.editor.text.body).toBe("one theirs");
  });

  it("writes down the canvas the note became when it was kept, so its library row finds the file", async () => {
    const link = fakeLink();
    link.keep = async () => {
      link.artifactId = "t9";
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Shopping", "milk"));
    await n.pause();
    await n.session.leave();
    await settle();
    expect(await n.file()).toMatchObject({ artifactId: "t9", unsent: false });
    expect(n.session.state.status).toBe("saved");
  });

  it("keeps the text as a version on the source when the person leaves, after it was sent", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    n.type(T("Leaving", "now"));
    await n.session.leave();
    expect(await n.file()).toMatchObject({ text: T("Leaving", "now") });
    await settle();
    expect(link.calls).toEqual(["open", "save", "keep"]);
  });

  it("asks the source to keep nothing while the text has not reached it", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Leaving", "offline"));
    await n.session.leave();
    await settle();
    expect(link.calls).toEqual(["open", "save"]);
    expect(await n.file()).toMatchObject({ unsent: true });
  });

  it("takes the source's text into the file when it answers after the note was left", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one\nmine"));
    link.answer = async (mine) => ({ text: { ...mine, body: "zero\none\nmine" } });
    await n.session.leave();
    await settle();
    expect(await n.file()).toMatchObject({ text: T("Plan", "zero\none\nmine"), unsent: false });
  });

  it("never shows an empty page for a note that didn't load", async () => {
    const link = fakeLink();
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: false, status: "failed" });
    n.type(T("typed into nothing"));
    await n.pause();
    expect(await n.file()).toBeUndefined();
    expect(link.calls).toEqual([]);
  });

  it("fills by itself after a read that failed, also when nothing else noticed the source was away", async () => {
    const link = fakeLink({ text: T("Plan", "one") });
    const read = link.open;
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    await n.pause(retryDelay(0));
    expect(n.session.state.loaded).toBe(false);
    link.open = read;
    await n.pause(retryDelay(1));
    expect(n.session.state).toMatchObject({ loaded: true, text: T("Plan", "one"), status: "saved", error: undefined });
    expect(n.timers).toEqual([]);
  });

  it("sends what waits by itself after a save that failed, also when the note was opened again", async () => {
    const record: NoteRecord = { key: "n1", text: T("Kept", "text"), updatedAt: 5, unsent: true, state: { newId: "new1" } };
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link, record, resumed: true });
    await n.session.start();
    expect(n.session.state.status).toBe("onPhone");
    link.answer = undefined;
    await n.pause(retryDelay(0));
    expect(link.saved).toEqual([T("Kept", "text")]);
    expect(n.session.state.status).toBe("saved");
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("tries nothing more by itself once the note was left", async () => {
    const link = fakeLink();
    link.answer = async () => {
      throw new Away("no network");
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("Offline"));
    await n.pause();
    await n.session.leave();
    await settle();
    expect(n.timers).toEqual([]);
  });

  it("opens from the phone's file when the source can't be reached", async () => {
    const record: NoteRecord = { key: "n1", text: T("Kept", "text"), updatedAt: 5, artifactId: "art1" };
    const link = fakeLink();
    link.open = async () => {
      throw new Away("no network");
    };
    const n = open({ link, record });
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: true, text: T("Kept", "text"), status: "onPhone" });
  });

  it("writes and sends nothing for a new note nobody wrote in", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    await n.session.leave();
    await settle();
    expect(link.calls).toEqual(["open"]);
    expect(await n.file()).toBeUndefined();
  });

  it("makes typing wait while an earlier draft needs a choice, then goes on with the text chosen", async () => {
    const old = { text: T("Plan", "my old draft"), updatedAt: 99 };
    const link = fakeLink({ text: T("Plan", "version 3"), old });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "version 3");
    expect(n.session.state.old).toEqual(old);
    n.session.typed(T("Plan", "typed anyway"));
    expect(n.session.state.text).toEqual(T("Plan", "version 3"));
    await n.session.useOld();
    expect(n.session.state.old).toBeUndefined();
    expect(n.editor.text).toEqual(T("Plan", "my old draft"));
  });

  it("says so when the phone can't write the file", async () => {
    const link = fakeLink();
    const n = open({ link });
    await n.session.start();
    diskOf(n.store).write = async () => {
      throw new Error("No room left on the phone.");
    };
    n.type(T("No room"));
    await expect(n.session.flush()).rejects.toThrow("No room");
    expect(n.session.state).toMatchObject({ status: "failed", error: "No room left on the phone." });
  });
});

describe("a note on a source, with things happening at once", () => {
  /** A note open with its first text on the source. */
  async function opened(text = T("Plan", "one")) {
    const link = fakeLink({ text });
    const n = open({ link });
    await n.session.start();
    n.editor.text = text;
    return { ...n, link };
  }

  it("never counts what was typed as sent because something changed elsewhere", async () => {
    const n = await opened();
    n.type(T("Plan", "one, two"));
    n.session.changed();
    await settle();
    expect(n.link.calls).toEqual(["open"]);
    await n.pause();
    expect(n.link.saved).toEqual([T("Plan", "one, two")]);
    expect(await n.file()).toMatchObject({ unsent: false });
  });

  it("sends what waits when it hears of a change with the pause long over", async () => {
    const n = await opened();
    n.link.answer = async () => {
      throw new Away();
    };
    n.type(T("Plan", "offline"));
    await n.pause();
    n.link.answer = undefined;
    n.session.changed();
    await settle();
    expect(n.link.calls).toEqual(["open", "save", "save"]);
    expect(n.session.state.status).toBe("saved");
  });

  it("has on the phone what is typed while a save is on its way, with that save's text beside it", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first"));
    await n.pause();
    n.type(T("Plan", "second"));
    await n.pause();
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: true });
    answer.open();
    await settle();
    expect(n.link.saved).toEqual([T("Plan", "first"), T("Plan", "second")]);
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: false });
  });

  it("writes nothing any more for a person who signed out while a save was on its way", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first account"));
    await n.session.leave();
    await n.store.clear();
    answer.open();
    await settle();
    expect(await n.file()).toBeUndefined();
    expect(n.link.calls).toEqual(["open", "save"]);
  });

  it("leaves the file to the page that opened the note again, whenever an answer to the first one comes", async () => {
    const n = await opened();
    const answer = gate();
    n.link.answer = async (mine) => {
      await answer.wait;
      return { text: mine };
    };
    n.type(T("Plan", "first"));
    await n.session.leave();
    const link = fakeLink();
    link.answer = async () => {
      throw new Away();
    };
    const again = open({ link, record: await n.file(), store: n.store, resumed: true });
    const started = again.session.start();
    again.type(T("Plan", "second"));
    await again.pause();
    answer.open();
    await started;
    await settle();
    expect(await n.file()).toMatchObject({ text: T("Plan", "second"), unsent: true });
  });

  it("keeps what is typed when an older app's draft appears, and sends it after Discard", async () => {
    const n = await opened();
    const old = { text: T("Plan", "private"), updatedAt: 7 };
    n.link.answer = async (mine) => {
      n.link.old = old;
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    expect(n.session.state).toMatchObject({ old, text: T("Plan", "typed"), status: "onPhone" });
    expect(n.editor.text).toEqual(T("Plan", "typed"));
    expect(await n.file()).toMatchObject({ text: T("Plan", "typed"), unsent: true });
    n.link.answer = undefined;
    n.link.old = undefined;
    await n.session.discardOld();
    expect(n.link.saved).toEqual([T("Plan", "typed")]);
    expect(n.session.state).toMatchObject({ old: undefined, status: "saved" });
  });

  it("keeps a line written elsewhere while Discard was pressed: it comes into the editor before anything is saved", async () => {
    const n = await opened();
    n.link.answer = async (mine) => {
      n.link.old = { text: T("Plan", "private"), updatedAt: 7 };
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    n.link.answer = undefined;
    n.link.old = undefined;
    n.link.discarded = async () => T("Plan", "typed\nfrom the agent");
    await n.session.discardOld();
    expect(n.editor.text).toEqual(T("Plan", "typed\nfrom the agent"));
    expect(n.link.saved).toEqual([T("Plan", "typed\nfrom the agent")]);
  });

  it("shows what was written elsewhere when a choice is refused, and leaves the choice open", async () => {
    const n = await opened();
    const old = { text: T("Plan", "private"), updatedAt: 7 };
    n.link.answer = async (mine) => {
      n.link.old = old;
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    n.link.discarded = async () => {
      throw new Waits(T("Plan", "typed\nfrom the agent"));
    };
    await n.session.discardOld();
    expect(n.editor.text).toEqual(T("Plan", "typed\nfrom the agent"));
    expect(n.session.state.old).toEqual(old);
    expect(n.link.saved).toEqual([]);
  });

  it("gives what is typed to the older draft the person goes on with", async () => {
    const n = await opened();
    n.link.answer = async (mine) => {
      n.link.old = { text: T("Plan", "private"), updatedAt: 7 };
      throw new Waits(mine);
    };
    n.type(T("Plan", "typed"));
    await n.pause();
    await n.session.useOld();
    expect(n.link.usedWith).toEqual(T("Plan", "typed"));
  });

  it("knows the note, and its events, once it was kept", async () => {
    const link = fakeLink();
    link.save = async (mine) => {
      link.calls.push("save");
      link.snapshot = () => ({ newId: "new1", revision: 1, draftId: "d1" });
      return { text: mine };
    };
    link.keep = async () => {
      link.artifactId = "t9";
      link.version = 1;
    };
    const n = open({ link });
    await n.session.start();
    n.type(T("New"));
    await n.pause();
    await n.session.keep();
    await settle();
    expect(n.session.state).toMatchObject({ artifactId: "t9", version: 1 });
    expect(n.session.isAbout({ ref: "p1", thread: "t9" })).toBe(true);
  });

  it("says so when the note was deleted elsewhere, and what is typed then becomes a new note", async () => {
    const n = await opened();
    n.type(T("Plan", "mine"));
    await n.pause();
    n.link.answer = async () => {
      throw new Gone();
    };
    n.session.changed();
    await settle();
    expect(n.session.state.error).toContain("deleted somewhere else");
    expect(await n.file()).toBeUndefined();
    n.link.answer = undefined;
    n.type(T("Plan", "still needed"));
    await n.pause();
    expect(n.link.saved.at(-1)).toEqual(T("Plan", "still needed"));
    expect(await n.file()).toMatchObject({ text: T("Plan", "still needed"), unsent: false });
  });

  it("leaves no error unheard when the pause ends and the phone is full", async () => {
    const n = await opened();
    const unheard: unknown[] = [];
    const hear = (e: unknown) => void unheard.push(e);
    process.on("unhandledRejection", hear);
    diskOf(n.store).write = async () => {
      throw new Error("No room left on the phone.");
    };
    n.type(T("Plan", "too much"));
    await n.pause();
    await settle();
    process.off("unhandledRejection", hear);
    expect(unheard).toEqual([]);
  });
});

describe("a note on this phone only", () => {
  it("is written to the phone and goes nowhere else", async () => {
    const n = open();
    await n.session.start();
    expect(n.session.state).toMatchObject({ loaded: true, status: "onPhone" });
    n.type(T("Private", "thought"));
    expect(n.session.state.status).toBe("saving");
    await n.pause();
    expect(n.session.state.status).toBe("onPhone");
    const file = await n.file();
    expect(file).toMatchObject({ text: T("Private", "thought") });
    expect(file?.unsent).toBeUndefined();
    expect(file?.state).toBeUndefined();
  });

  it("takes no part in what happens on a source", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Mine", "words"));
    await n.pause();
    expect(n.session.isAbout({ ref: "d1", thread: "t9" })).toBe(false);
    n.session.changed();
    await settle();
    expect(n.session.state).toMatchObject({ text: T("Mine", "words"), status: "onPhone" });
    expect((await n.file())?.state).toBeUndefined();
  });

  it("keeps a version to go back to on leaving and after five minutes without a change", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Private", "one"));
    await n.pause();
    await n.pause(NOTE_IDLE_MS);
    expect((await n.file())?.versions?.map((v) => v.text.body)).toEqual(["one"]);
    n.type(T("Private", "two"));
    await n.session.leave();
    expect((await n.file())?.versions?.map((v) => v.text.body)).toEqual(["one", "two"]);
  });

  it("writes nothing more once the note was moved away, also not on leaving", async () => {
    const n = open();
    await n.session.start();
    n.type(T("Private", "one"));
    await n.session.flush();
    await n.store.remove("n1");
    n.session.gone();
    await n.session.leave();
    expect(await n.file()).toBeUndefined();
  });

  it("puts an earlier text back and keeps the one it replaces", async () => {
    const record: NoteRecord = { key: "n1", text: T("Private", "two"), updatedAt: 5, versions: [{ at: 1, text: T("Private", "one") }] };
    const n = open({ record });
    await n.session.start();
    await n.session.putBack(T("Private", "one"));
    expect(n.editor.text).toEqual(T("Private", "one"));
    const file = await n.file();
    expect(file?.text).toEqual(T("Private", "one"));
    expect(file?.versions?.map((v) => v.text.body)).toEqual(["one", "two", "one"]);
  });

  it("writes the file again on a retry, once there is room", async () => {
    const n = open();
    await n.session.start();
    const write = n.disk.write;
    n.disk.write = async () => {
      throw new Error("full");
    };
    n.type(T("mine"));
    await n.pause();
    expect(n.session.state.status).toBe("failed");
    n.disk.write = write;
    n.session.retry();
    await settle();
    expect((await n.file())?.text.title).toBe("mine");
    expect(n.session.state.status).toBe("onPhone");
  });

  it("keeps the words typed a moment ago when an earlier text is put back", async () => {
    const n = open();
    await n.session.start();
    n.type(T("first"));
    await n.pause();
    await n.pause(NOTE_IDLE_MS);
    n.type(T("second"));
    await n.session.putBack(T("first"));
    expect((await n.file())?.versions?.map((v) => v.text.title)).toEqual(["first", "second", "first"]);
  });
});

describe("typing while another device's line comes in", () => {
  /** The other device's text is on its way, and its answer waits. */
  async function comingIn() {
    const link = fakeLink({ text: T("Plan", "one") });
    const n = open({ link });
    await n.session.start();
    n.editor.text = T("Plan", "one");
    const answer = gate();
    link.answer = async () => {
      await answer.wait;
      link.answer = undefined;
      return { text: T("Plan", "other"), unkept: true };
    };
    return { link, n, answer };
  }

  it("has what was typed on the phone when the person leaves before the answer, and after it", async () => {
    const { n, answer } = await comingIn();
    n.session.changed();
    await settle();
    n.type(T("Plan", "mine"));
    await n.session.leave();
    expect(await n.file()).toMatchObject({ text: { body: "mine" }, unsent: true });
    answer.open();
    await settle();
    expect((await n.file())?.text.body).toContain("mine");
  });

  it("saves the line too when the editor couldn't take it", async () => {
    const { link, n, answer } = await comingIn();
    n.session.changed();
    await settle();
    n.editor.refuse = 1;
    answer.open();
    await settle();
    n.type(T("Plan", `${n.editor.text.body} more`));
    await n.pause();
    expect(link.saved.at(-1)?.body).toContain("other");
  });

  it("shows it when what was typed is taken back before the pause is over", async () => {
    const { n, answer } = await comingIn();
    n.type(T("Plan", "temporary"));
    n.session.changed();
    await settle();
    n.type(T("Plan", "one"));
    answer.open();
    await n.pause();
    expect(n.editor.text.body).toBe("other");
  });
});

it("reads a note once: words typed while a second read waited for its turn stay", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  const read = gate();
  const first = link.open.bind(link);
  link.open = async (mine) => {
    await read.wait;
    return first(mine);
  };
  const n = open({ link });
  const started = n.session.start();
  await settle();
  // The connection is back while the note is still loading.
  n.session.retry();
  read.open();
  await started;
  n.type(T("Plan", "one and mine"));
  await settle();
  expect(n.editor.text.body).toBe("one and mine");
  await n.pause();
  expect(link.saved.at(-1)?.body).toBe("one and mine");
});

it("a page that was left and hears of a deletion leaves the file to the page that is open now", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  const a = open({ link });
  await a.session.start();
  const answer = gate();
  link.answer = async () => {
    await answer.wait;
    throw new Gone();
  };
  a.session.changed();
  await settle();
  await a.session.leave();
  const next = gate();
  const newer = fakeLink();
  newer.answer = async () => {
    await next.wait;
    throw new Away();
  };
  const b = open({ store: a.store, link: newer, record: await a.file(), resumed: true });
  void b.session.start();
  b.type(T("Plan", "pending"));
  await b.session.flush();
  expect(await b.file()).toMatchObject({ unsent: true, text: { body: "pending" } });
  answer.open();
  await settle();
  expect((await b.file())?.text.body).toBe("pending");
});

describe("before a note is left", () => {
  const full = (n: ReturnType<typeof open>) => {
    const write = n.disk.write.bind(n.disk);
    n.disk.write = () => Promise.reject(new Error("ENOSPC"));
    return () => void (n.disk.write = write);
  };
  it("nothing is asked once the phone has the words", async () => {
    const n = open({ link: fakeLink() });
    await n.session.start();
    expect(n.session.safe()).toBeUndefined();
    n.type(T("Plan", "one"));
    expect(await n.session.safe()).toBe(true);
    expect(n.session.safe()).toBeUndefined();
  });

  it("words that only the screen has are not safe, until the phone or the source takes them", async () => {
    const link = fakeLink();
    link.answer = () => Promise.reject(new Away("offline"));
    const n = open({ link });
    await n.session.start();
    const room = full(n);
    n.type(T("Plan", "one"));
    expect(await n.session.safe()).toBe(false);
    // Also later, with nothing typed since.
    expect(await n.session.safe()).toBe(false);
    link.answer = undefined;
    expect(await n.session.safe()).toBe(true);
    n.type(T("Plan", "one two"));
    room();
    expect(await n.session.safe()).toBe(true);
    expect((await n.file())?.text.body).toBe("one two");
  });

  it("a source that doesn't answer is not waited for", async () => {
    const link = fakeLink();
    link.answer = () => new Promise(() => {});
    const n = open({ link });
    await n.session.start();
    full(n);
    n.type(T("Plan", "one"));
    const safe = n.session.safe();
    await settle();
    await n.pause(SAFE_WAIT_MS);
    expect(await safe).toBe(false);
  });

  it("a note of this phone only has nowhere else to go", async () => {
    const n = open();
    await n.session.start();
    full(n);
    n.type(T("Plan", "one"));
    expect(await n.session.safe()).toBe(false);
  });
});
