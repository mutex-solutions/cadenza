// A note of somebody else on the phone: when it goes out, and what stays once it is closed to you.
import { describe, expect, it } from "vitest";
import { MEMBER_SAVE_AFTER_MS } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { NoteRecord } from "./store";
import { NOTE_PAUSE_MS } from "./timing";
import { Closed, fakeLink, gate, open, settle, T } from "./session.fake";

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

  it("another's version comes in while you write, and what is said of it is on the screen", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one two"));
    await n.pause();
    link.answer = async () => ({ text: T("Plan", "one two\nLea"), strip: { text: "Lea changed lines", version: 2 } });
    n.session.changed();
    await settle();
    expect(n.session.state).toMatchObject({ text: T("Plan", "one two\nLea"), status: "onPhone", strip: { version: 2 } });
    expect(await n.file()).toMatchObject({ text: T("Plan", "one two\nLea"), unsent: true });
    expect(link.saved).toEqual([]);
    await n.pause(MEMBER_SAVE_AFTER_MS);
    expect(link.saved).toEqual([T("Plan", "one two\nLea")]);
  });

  it("going back to the text from before another's version is a change that goes out", async () => {
    const link = theirs();
    const n = open({ link });
    await n.session.start();
    n.type(T("Plan", "one two"));
    link.answer = async () => ({ text: T("Plan", "one two\nLea") });
    n.session.changed();
    await settle();
    expect(n.editor.text).toEqual(T("Plan", "one two\nLea"));
    link.answer = undefined;
    n.type(T("Plan", "one"));
    await n.pause(MEMBER_SAVE_AFTER_MS);
    expect(link.saved).toEqual([T("Plan", "one")]);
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

it("a source that asks to wait is asked again only once that time is over", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  link.answer = async () => {
    throw new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 42 });
  };
  const n = open({ link });
  await n.session.start();
  n.type(T("Plan", "one two"));
  await n.pause();
  expect(n.session.state.status).toBe("onPhone");
  link.answer = undefined;
  await n.pause(42_000);
  expect(link.saved).toEqual([T("Plan", "one two")]);
  expect(n.session.state.status).toBe("saved");
});

it.each([undefined, { handle: "long", name: "Long" }])("typing on doesn't end the wait a source asked for (owner %j)", async (owner) => {
  const link = Object.assign(fakeLink({ text: T("Plan", "one") }), { owner });
  link.answer = async () => {
    throw new ApiError("rate_limited", "too many attempts", 429, undefined, undefined, { retryAfter: 42 });
  };
  const n = open({ link });
  await n.session.start();
  const pauseMs = owner ? MEMBER_SAVE_AFTER_MS : NOTE_PAUSE_MS;
  n.type(T("Plan", "one two"));
  await n.pause(pauseMs);
  const saves = () => link.calls.filter((c) => c === "save").length;
  expect(saves()).toBe(1);
  link.answer = undefined;
  n.type(T("Plan", "one two three"));
  await n.pause(pauseMs);
  expect(saves()).toBe(1);
  // What waits for the end of the 42 seconds; the first of the two that sends is the only one.
  for (const t of n.timers.filter((x) => x.ms > 41_000)) {
    if (n.timers.includes(t)) await n.pause(t.ms);
  }
  expect(saves()).toBe(2);
  expect(link.saved).toEqual([T("Plan", "one two three")]);
});

it("typing during a save respects the wait in its reply", async () => {
  const link = fakeLink({ text: T("Plan", "one") });
  const n = open({ link });
  await n.session.start();
  link.answer = async () => {
    n.type(T("Plan", "latest"));
    throw new ApiError("rate_limited", "wait", 429, undefined, undefined, { retryAfter: 42 });
  };
  n.type(T("Plan", "mine"));
  await n.pause();
  link.answer = undefined;
  await n.pause();
  expect(link.calls.filter((c) => c === "save")).toHaveLength(1);
  await n.pause(42_000);
  expect(link.saved).toEqual([T("Plan", "latest")]);
});
