import { describe, expect, it, vi } from "vitest";
import type { Client } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { wordsKey, type Words } from "./unsent.ts";
import { UnsentMarks } from "./unsentMarks.ts";

const view = { thread: { id: "t1" }, posts: [{ id: "p1" }], questions: [{ id: "q1" }], replies: [] } as unknown as ThreadView;
const settle = () => new Promise((r) => setTimeout(r, 0));

function setup(call = vi.fn((_name: string, _opts?: unknown): Promise<unknown> => Promise.resolve({}))) {
  const words = new Map<string, Words>();
  let changed: () => void = () => undefined;
  const others: UnsentMarks[] = [];
  const marks = new UnsentMarks(
    { call } as unknown as Pick<Client, "call">,
    (key) => words.get(key) ?? {},
    (f) => ((changed = f), () => undefined),
    (id) => others.forEach((o) => o.goneElsewhere(id)),
  );
  const write = async (key: string, w: Words) => {
    words.set(key, w);
    changed();
    await settle();
  };
  const told = () => call.mock.calls.map(([, o]) => (o as { body: { unsent: boolean } }).body.unsent);
  return { marks, others, write, told, call };
}

describe("UnsentMarks", () => {
  it("says nothing without words, once when they start and once when they are gone", async () => {
    const { marks, write, told, call } = setup();
    marks.shown(view, true);
    await settle();
    expect(told()).toEqual([]);
    await write(wordsKey.answer("q1"), { text: "ye" });
    await write(wordsKey.answer("q1"), { text: "yes" });
    expect(told()).toEqual([true]);
    // Never the words themselves.
    expect(call.mock.calls[0]).toEqual(["artifact-unsent", { params: { id: "t1" }, body: { unsent: true } }]);
    await write(wordsKey.answer("q1"), {});
    expect(told()).toEqual([true, false]);
  });

  it.each([wordsKey.comments("p1"), wordsKey.spots("p1")])("counts the comments kept under %s", async (key) => {
    const { marks, write, told } = setup();
    marks.shown(view, true);
    await write(key, { list: "[{}]" });
    await write(key, {});
    expect(told()).toEqual([true, false]);
  });

  it.each([wordsKey.comment("p1"), wordsKey.changes("q1"), wordsKey.again("q1")])("counts words under %s", async (key) => {
    const { marks, write, told } = setup();
    marks.shown(view, true);
    await write(key, { text: "x" });
    expect(told()).toEqual([true]);
  });

  it("says it again when the artifact is opened again, not on every update", async () => {
    const { marks, write, told } = setup();
    marks.shown(view, true);
    await write(wordsKey.answer("q1"), { text: "yes" });
    marks.shown(view, false);
    await settle();
    expect(told()).toEqual([true]);
    marks.shown(view, true);
    await settle();
    expect(told()).toEqual([true, true]);
  });

  it("ends with what is true when the words go while a call is on its way", async () => {
    let answer: (v: unknown) => void = () => undefined;
    const call = vi.fn((_name: string, _opts?: unknown): Promise<unknown> => Promise.resolve({}));
    call.mockImplementationOnce(() => new Promise((r) => (answer = r)));
    const { marks, write, told } = setup(call);
    marks.shown(view, true);
    await write(wordsKey.answer("q1"), { text: "yes" });
    await write(wordsKey.answer("q1"), {});
    expect(told()).toEqual([true]);
    answer({});
    await settle();
    expect(told()).toEqual([true, false]);
  });

  // Two tabs of one browser: the server knows only the browser.
  it("keeps the mark while another tab still has words, whatever order they go in", async () => {
    let held = false;
    const server = vi.fn((_name: string, opts?: unknown): Promise<unknown> => {
      held = (opts as { body: { unsent: boolean } }).body.unsent;
      return Promise.resolve({});
    });
    const a = setup(server);
    const b = setup(server);
    a.others.push(b.marks);
    b.others.push(a.marks);
    a.marks.shown(view, true);
    b.marks.shown(view, true);
    await a.write(wordsKey.answer("q1"), { text: "half" });
    await b.write(wordsKey.comment("p1"), { text: "hm" });
    await b.write(wordsKey.comment("p1"), {});
    expect(held).toBe(true);
    await a.write(wordsKey.answer("q1"), {});
    expect(held).toBe(false);
  });

  it("says again that words wait when another tab's came between the call and its answer", async () => {
    let answer: (v: unknown) => void = () => undefined;
    const call = vi.fn((_name: string, _opts?: unknown): Promise<unknown> => Promise.resolve({}));
    call.mockImplementationOnce(() => new Promise((r) => (answer = r)));
    const { marks, write, told } = setup(call);
    marks.shown(view, true);
    await write(wordsKey.answer("q1"), { text: "yes" });
    marks.goneElsewhere("t1");
    answer({});
    await settle();
    expect(told()).toEqual([true, true]);
  });

  it("stays quiet on a server that doesn't know the call, and tries again at the next change", async () => {
    const call = vi.fn((_name: string, _opts?: unknown): Promise<unknown> => Promise.reject(new Error("no such API call")));
    const { marks, write, told } = setup(call);
    marks.shown(view, true);
    await write(wordsKey.answer("q1"), { text: "y" });
    expect(told()).toEqual([true]);
    await write(wordsKey.answer("q1"), { text: "ye" });
    expect(told()).toEqual([true, true]);
  });
});
