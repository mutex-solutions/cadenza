// What an open note says while its send has no answer for some seconds, in fake time.
import { describe, expect, it } from "vitest";
import { SlowSend } from "@cadenza/app-state";
import { Away, fakeLink, gate, open, settle, T } from "./session.fake";
import { NOTE_PAUSE_MS } from "./timing";

const STEP_MS = 100;

/** A note whose source answers each save after `ms`, as `end` says, and what the page said, each word once in a row. */
async function slowNote(ms: number, end?: () => Error, link = fakeLink()) {
  const n = open({ link });
  let now = 0;
  const due: { at: number; go: () => void }[] = [];
  link.answer = (mine) => new Promise((ok, no) => due.push({ at: now + ms, go: () => (end ? no(end()) : ok({ text: mine })) }));
  await n.session.start();
  n.states.length = 0;
  const pass = async (time: number) => {
    for (let i = 0; i < time; i += STEP_MS) {
      now += STEP_MS;
      for (const d of due.filter((x) => x.at <= now)) due.splice(due.indexOf(d), 1)[0]?.go();
      for (const t of n.timers) t.ms -= STEP_MS;
      for (const t of n.timers.filter((x) => x.ms <= 0)) {
        n.timers.splice(n.timers.indexOf(t), 1);
        t.f();
      }
      await settle();
    }
  };
  const said = () => n.states.map((s) => s.status).filter((s, i, all) => s !== all[i - 1]);
  return { ...n, link, pass, said };
}

describe("a send that takes long", () => {
  it.each([1000, 3000, 5000])("of %i ms says Saving…, then Saved, and nothing between", async (ms) => {
    const n = await slowNote(ms);
    n.type(T("Plan", "milk"));
    await n.pass(NOTE_PAUSE_MS + ms + 500);
    expect(n.said()).toEqual(["saving", "saved"]);
  });

  it("of 8 seconds says once that the words are on the phone, then Saved", async () => {
    const n = await slowNote(8000);
    n.type(T("Plan", "milk"));
    await n.pass(NOTE_PAUSE_MS + 8500);
    expect(n.said()).toEqual(["saving", "onPhone", "saved"]);
  });

  it("says that they are on the phone long before a source that is gone lets go", async () => {
    const n = await slowNote(60_000, () => new Away("no network"));
    n.type(T("Plan", "written offline"));
    await n.pass(NOTE_PAUSE_MS + SlowSend.AFTER_MS);
    expect(n.session.state.status).toBe("onPhone");
    expect(await n.file()).toMatchObject({ text: T("Plan", "written offline"), unsent: true });
    await n.pass(60_000);
    expect(n.said()).toEqual(["saving", "onPhone"]);
  });

  it("says Saving… for each word typed on, until the file has that one too", async () => {
    const n = await slowNote(60_000);
    n.type(T("Plan", "one"));
    await n.pass(NOTE_PAUSE_MS + SlowSend.AFTER_MS);
    n.type(T("Plan", "one two"));
    expect(n.session.state.status).toBe("saving");
    await n.pass(NOTE_PAUSE_MS);
    expect(n.session.state.status).toBe("onPhone");
    expect((await n.file())?.text).toEqual(T("Plan", "one two"));
  });

  it("an edit still going to the file cannot mark its undo as saved on the phone", async () => {
    const n = await slowNote(60_000);
    const first = T("Plan", "milk");
    const second = T("Plan", "milk and eggs");
    n.type(first);
    await n.pass(NOTE_PAUSE_MS);
    const writing = gate();
    n.disk.hold = writing.wait;
    n.type(second);
    await n.pass(SlowSend.AFTER_MS - STEP_MS);
    n.type(first);
    await n.pass(STEP_MS);
    writing.open();
    await settle();
    expect((await n.file())?.text).toEqual(second);
    expect(n.session.state.status).toBe("saving");
    await n.pass(NOTE_PAUSE_MS);
    expect((await n.file())?.text).toEqual(first);
    expect(n.session.state.status).toBe("onPhone");
  });

  it("never says that they are on the phone while the file isn't written", async () => {
    const n = await slowNote(60_000);
    let written = () => {};
    const write = n.disk.write;
    n.disk.write = async (...a) => {
      await new Promise<void>((r) => (written = r));
      return write(...a);
    };
    n.type(T("Plan", "milk"));
    await n.pass(20_000);
    expect(n.said()).toEqual(["saving"]);
    written();
    await n.pass(STEP_MS);
    expect(n.said()).toEqual(["saving", "onPhone"]);
  });

  it("says Not saved when the phone can't write the file, however long the send takes", async () => {
    const n = await slowNote(60_000);
    n.disk.write = async () => {
      throw new Error("full");
    };
    n.type(T("Plan", "milk"));
    await n.pass(20_000);
    expect(n.session.state).toMatchObject({ status: "failed", error: "full" });
  });

  it("shows a refusal of the source, late as it is", async () => {
    const n = await slowNote(8000, () => new Error("Text is too long."));
    n.type(T("Plan", "milk"));
    await n.pass(NOTE_PAUSE_MS + 8500);
    expect(n.said()).toEqual(["saving", "onPhone", "failed"]);
    expect(n.session.state.error).toBe("Text is too long.");
    // Trying again doesn't take it back before there is an answer.
    n.session.retry();
    await n.pass(7000);
    expect(n.session.state).toMatchObject({ status: "failed", error: "Text is too long." });
  });

  it("counts from when the words should go, also while a read hangs before them", async () => {
    const n = await slowNote(30_000, () => new Away("no network"), fakeLink({ text: T("Plan", "one") }));
    n.session.changed();
    await n.pass(STEP_MS);
    n.type(T("Plan", "one two"));
    await n.pass(NOTE_PAUSE_MS + SlowSend.AFTER_MS);
    expect(n.link.calls).toEqual(["open", "refresh"]);
    expect(n.session.state.status).toBe("onPhone");
  });
});
