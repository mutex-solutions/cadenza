// Closed editors on different sources, with the same note id and different words.
import { noteServer } from "@cadenza/app-state/test/notes";
import { createClient } from "@cadenza/app-transport";
import { afterEach, expect, it, vi } from "vitest";
import type { KeptNote } from "../features/artifact/note/noteSending.ts";
import { startNote } from "../features/artifact/note/noteStart.ts";
import { startBackground } from "./background.ts";
import { cameIn } from "./kept.ts";
import { keepUnsentNote, noteLeft, unsentNotes } from "./keptNotes.ts";
import type { Services } from "./services.tsx";
import { forgetWords, HOME, noteServer as remember } from "./unsentWords.ts";

vi.mock("./settingsSync.ts", () => ({ startSettingsSync: () => () => {} }));
vi.mock("./notificationShows.ts", () => ({ sendKeptShows: () => () => {} }));
vi.mock("./settledQuestions.ts", () => ({ closeSettledQuestions: () => () => {} }));

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  forgetWords();
});

function destination(scope: string, holdAt = 0) {
  const gate = Promise.withResolvers<void>();
  let calls = 0;
  const original = scope.repeat(16);
  const address = { id: original, online: true, owner: "same" };
  const server = noteServer(({ path }) => {
    if (path.endsWith("/version")) return { body: { features: ["notes"], server_id: address.id } };
    if (path.endsWith("/me")) return { body: { owner_id: address.owner, server_id: address.id } };
    return undefined;
  });
  server.note("t_1", "one");
  const client = createClient({
    fetch: async (input, init) => {
      if (++calls === holdAt) await gate.promise;
      if (!address.online) throw new TypeError("offline");
      return server.fetch(input, init);
    },
  });
  remember(scope, original);
  const base = { title: "T", body: "one", files: [] };
  const body = `one\n${scope}`;
  const state = { artifactId: "t_1", newId: `d_${scope}`, revision: 0, baseVersion: 1, base };
  const queue = () => keepUnsentNote(scope, { scope, note: "a:t_1", at: 1, kept: { text: { ...base, body }, state } });
  function check(sent: boolean) {
    expect(server.saves().map((s) => s.body)).toEqual(sent ? [body] : []);
    expect(server.text("t_1")).toBe(sent ? body : "one");
    expect(unsentNotes<KeptNote>(scope).map((n) => n.entry.kept.text.body)).toEqual(sent ? [] : [body]);
  }
  return { client, address, original, check, queue, calls: () => calls, release: gate.resolve };
}

function begin(home: ReturnType<typeof destination>, others: Record<string, ReturnType<typeof destination>>) {
  cameIn.set(home.client, "same");
  return startBackground(home.client, {
    sources: { getState: () => ({ sources: Object.keys(others).map((id) => ({ source: { id } })) }), scope: (id: string) => others[id] },
    sync: { getState: () => ({ connection: "offline" }), subscribe: () => () => {} },
    toaster: { show: vi.fn() },
  } as unknown as Services);
}

it.each(["home offline", "home replaced", "second replaced", "home owner changed"])(
  "sends only to the available original source: %s",
  async (reason) => {
    vi.useFakeTimers();
    vi.stubGlobal("navigator", {});
    const home = destination(HOME);
    const second = destination("b");
    home.queue();
    second.queue();
    if (reason === "home offline") home.address.online = false;
    if (reason === "home replaced") home.address.id = second.original;
    if (reason === "second replaced") second.address.id = home.original;
    if (reason === "home owner changed") home.address.owner = "other";
    const stop = begin(home, { b: second });
    try {
      await vi.dynamicImportSettled();
      await vi.advanceTimersByTimeAsync(10_000);
      home.check(reason === "second replaced");
      second.check(reason !== "second replaced");
      Object.assign(home.address, { online: true, id: home.original, owner: "same" });
      second.address.id = second.original;
      await vi.advanceTimersByTimeAsync(20_000);
      window.dispatchEvent(new Event("online"));
      await vi.advanceTimersByTimeAsync(0);
      home.check(true);
      second.check(true);
    } finally {
      stop();
    }
  },
);

it.each(["late close", "new editor", "replacement", "retry"])("a slow home does not hold another source: %s", async (reason) => {
  vi.useFakeTimers();
  vi.stubGlobal("navigator", {});
  const opening = reason === "new editor";
  const held = opening ? 2 : 1;
  const home = destination(HOME, held);
  const b = destination("b");
  const c = destination("c");
  home.queue();
  c.queue();
  if (opening) b.queue();
  const stop = begin(home, { b, c });
  const opened: string[] = [];
  const open = async (scope: string, target: typeof home) => {
    const note = await startNote(target.client, scope, {});
    note.release();
    opened.push(scope);
  };
  try {
    await vi.dynamicImportSettled();
    await vi.advanceTimersByTimeAsync(0);
    expect(home.calls()).toBe(held);
    c.check(true);
    if (opening) {
      b.check(true);
      void open(HOME, home);
      void open("b", b);
    } else {
      if (reason === "replacement") b.address.id = home.original;
      if (reason === "retry") b.address.online = false;
      b.queue();
      noteLeft();
      noteLeft();
      await vi.advanceTimersByTimeAsync(0);
      if (reason === "retry") {
        b.check(false);
        b.address.online = true;
      }
    }
    await vi.advanceTimersByTimeAsync(5_000);
    expect(home.calls()).toBe(held);
    home.check(false);
    if (opening) expect([...opened]).toEqual(["b"]);
    b.check(reason !== "replacement");
    if (reason === "replacement") {
      expect(b.calls()).toBeGreaterThan(0);
      b.address.id = b.original;
      window.dispatchEvent(new Event("online"));
      await vi.advanceTimersByTimeAsync(0);
      b.check(true);
    }
  } finally {
    home.release();
    await vi.advanceTimersByTimeAsync(0);
    stop();
  }
  if (opening) expect([...opened]).toEqual(["b", HOME]);
  home.check(true);
  c.check(true);
  b.check(true);
});
