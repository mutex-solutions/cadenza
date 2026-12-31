// The note text a closed page left in this browser goes out by itself: also when only its send lost the line, and when
// the page opened without the server and never heard "offline".
import { createClient } from "@cadenza/app-transport";
import { NoteHold } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { sendSourceNotes } from "../features/artifact/note/noteSending.ts";
import { keepUnsentNote, unsentNotes } from "./keptNotes.ts";
import { sendKeptNotes } from "./sendKeptNotes.ts";
import { forgetWords } from "./unsentWords.ts";

const MINUTE = 60_000;
type State = "connecting" | "live" | "offline";

function setup(start: State) {
  const fails = { status: 0, only: "" };
  const server = noteServer(({ method, body }) =>
    fails.status && method === "POST" && (!fails.only || (body as { body?: string } | undefined)?.body === fails.only)
      ? { status: fails.status, body: { error: { kind: "internal", message: "failed" } } }
      : undefined,
  );
  const asked: number[] = [];
  const client = createClient({
    fetch: (...args) => {
      asked.push(Date.now());
      return server.fetch(...args);
    },
  });
  let state = start;
  const heard = new Set<() => void>();
  const connection = { getState: () => ({ connection: state }), subscribe: (f: () => void) => (heard.add(f), () => void heard.delete(f)) };
  const keep = (body: string, n = 1) => {
    const text = { title: "Trip", body, files: [] };
    keepUnsentNote(`e${n}`, { scope: "home", note: `d:n${n}`, at: n, kept: { text, state: new NoteHold(client).snapshot() } });
  };
  keep("pack");
  const sources = { getState: () => ({ sources: [] }), scope: () => undefined };
  stop = sendKeptNotes(connection, (id) => sendSourceNotes(client, sources, id));
  return {
    server,
    fails,
    keep,
    asked,
    says(next: State) {
      state = next;
      heard.forEach((f) => f());
    },
  };
}
let stop = () => {};

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
});
afterEach(() => {
  stop();
  vi.useRealTimers();
});

it.each([2, 30])("sends it within %i minutes when only the send lost the line", async (minutes) => {
  const s = setup("live");
  s.server.state.down = true;
  await vi.advanceTimersByTimeAsync(100);
  s.server.state.down = false;
  await vi.advanceTimersByTimeAsync(minutes * MINUTE);
  expect(s.server.versions("t_1")).toEqual(["pack"]);
  expect(unsentNotes("home")).toEqual([]);
});

it.each([2, 30])("sends it within %i minutes after a start without the server that never was offline", async (minutes) => {
  const s = setup("connecting");
  s.server.state.down = true;
  await vi.advanceTimersByTimeAsync(100);
  s.server.state.down = false;
  s.says("live");
  await vi.advanceTimersByTimeAsync(minutes * MINUTE);
  expect(s.server.versions("t_1")).toEqual(["pack"]);
});

it("makes one version when the line was lost after the server took it", async () => {
  const s = setup("live");
  s.server.state.loseAnswer = true;
  await vi.advanceTimersByTimeAsync(30 * MINUTE);
  expect([s.server.notes.size, s.server.versions("t_1")]).toEqual([1, ["pack"]]);
});

it("asks a server that is away for an hour once a minute at the most, and nothing once all is sent", async () => {
  const s = setup("live");
  s.server.state.down = true;
  await vi.advanceTimersByTimeAsync(60 * MINUTE);
  expect(s.asked.length).toBeLessThan(70);
  s.server.state.down = false;
  await vi.advanceTimersByTimeAsync(2 * MINUTE);
  s.asked.length = 0;
  await vi.advanceTimersByTimeAsync(60 * MINUTE);
  expect([s.asked.length, vi.getTimerCount()]).toEqual([0, 0]);
});

it.each([500, 502, 503])("sends it after the server answered %i once", async (status) => {
  const s = setup("live");
  s.fails.status = status;
  await vi.advanceTimersByTimeAsync(100);
  expect(unsentNotes("home")).toHaveLength(1);
  s.fails.status = 0;
  await vi.advanceTimersByTimeAsync(10_000);
  expect([s.server.notes.size, s.server.versions("t_1")]).toEqual([1, ["pack"]]);
});

it("sends the others beside a text the server always fails at", async () => {
  const s = setup("live");
  Object.assign(s.fails, { status: 500, only: "pack" });
  s.keep("two", 2);
  s.keep("three", 3);
  await vi.advanceTimersByTimeAsync(2 * MINUTE);
  expect([...s.server.notes.values()].flatMap((n) => n.versions.map((v) => v.body))).toEqual(["two", "three"]);
  expect(unsentNotes("home")).toHaveLength(1);
});
