import { steadyNow } from "@cadenza/app-transport";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { keepUnsentNote, noteLeft, dropUnsentNote, storedNote } from "./keptNotes.ts";
import { sendKeptNotes } from "./sendKeptNotes.ts";
import { forgetWords } from "./unsentWords.ts";

function connection(start: "live" | "offline" = "live") {
  let state = start;
  const heard = new Set<() => void>();
  return {
    getState: () => ({ connection: state }),
    subscribe: (f: () => void) => (heard.add(f), () => void heard.delete(f)),
    set(next: "live" | "offline") {
      state = next;
      heard.forEach((f) => f());
    },
  };
}

const keep = () => keepUnsentNote("e1", { scope: "home", note: "d:n1", kept: { text: "typed" }, at: 1 });
const sent = () => dropUnsentNote("home", "e1", storedNote("home", "e1"));
let stop = () => {};

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

it("sends nothing while nothing waits", async () => {
  const sendAll = vi.fn(async () => undefined);
  stop = sendKeptNotes(connection(), sendAll);
  await vi.advanceTimersByTimeAsync(120_000);
  expect(sendAll).not.toHaveBeenCalled();
});

it("sends what a closed tab left when the app starts", async () => {
  keep();
  const sendAll = vi.fn(async () => sent());
  stop = sendKeptNotes(connection(), sendAll);
  await vi.advanceTimersByTimeAsync(120_000);
  expect(sendAll).toHaveBeenCalledTimes(1);
});

it("sends what an editor left behind when it closed, while the app stays open", async () => {
  const sendAll = vi.fn(async () => sent());
  stop = sendKeptNotes(connection(), sendAll);
  keep();
  noteLeft();
  await vi.advanceTimersByTimeAsync(0);
  expect(sendAll).toHaveBeenCalledTimes(1);
});

it("tries again after pauses that grow while the server is away, and at once when the connection is back", async () => {
  keep();
  const c = connection("offline");
  let away = true;
  const sendAll = vi.fn(async () => {
    if (!away) sent();
  });
  stop = sendKeptNotes(c, sendAll);
  await vi.advanceTimersByTimeAsync(0);
  expect(sendAll).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(5_000);
  expect(sendAll).toHaveBeenCalledTimes(2);
  await vi.advanceTimersByTimeAsync(5_000);
  expect(sendAll).toHaveBeenCalledTimes(2);
  away = false;
  c.set("live");
  await vi.advanceTimersByTimeAsync(0);
  expect(sendAll).toHaveBeenCalledTimes(3);
  await vi.advanceTimersByTimeAsync(600_000);
  expect(sendAll).toHaveBeenCalledTimes(3);
});

it("stops", async () => {
  keep();
  const sendAll = vi.fn(async () => undefined);
  sendKeptNotes(connection(), sendAll)();
  await vi.advanceTimersByTimeAsync(600_000);
  expect(sendAll).toHaveBeenCalledTimes(1);
});

it("sends what another tab left as it closed while the server was away, once the connection is back", async () => {
  const c = connection();
  const sendAll = vi.fn(async () => sent());
  stop = sendKeptNotes(c, sendAll);
  c.set("offline");
  // The other tab stores its text and is closed. This one hears nothing of it.
  keep();
  c.set("live");
  await vi.advanceTimersByTimeAsync(120_000);
  expect(sendAll).toHaveBeenCalledTimes(1);
});

it("wakes at the closed notes deadline instead of the offline interval", async () => {
  keep();
  const sendAll = vi.fn(async () => ({ until: steadyNow() + 42_000, other: false }));
  stop = sendKeptNotes(connection(), sendAll);
  await vi.advanceTimersByTimeAsync(41_999);
  expect(sendAll).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(1);
  expect(sendAll).toHaveBeenCalledTimes(2);
});

it("finishes the active save before sending newer words once", async () => {
  keep();
  const gate = Promise.withResolvers<void>();
  const seen: (string | undefined)[] = [];
  const send = async (id: string) => {
    const stored = storedNote(id, "e1");
    seen.push(stored);
    await gate.promise;
    dropUnsentNote(id, "e1", stored);
  };
  const first = storedNote("home", "e1");
  stop = sendKeptNotes(connection(), send);
  const next = keepUnsentNote("e1", { scope: "home", note: "d:n1", kept: { text: "later" }, at: 2 });
  noteLeft();
  noteLeft();
  expect(seen).toEqual([first]);
  gate.resolve();
  await vi.advanceTimersByTimeAsync(5_000);
  expect(seen).toEqual([first, next]);
  expect(storedNote("home", "e1")).toBeUndefined();
});
