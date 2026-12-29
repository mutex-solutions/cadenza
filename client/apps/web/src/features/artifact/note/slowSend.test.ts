// What the note page says while a save has no answer for some seconds.
import { createClient } from "@cadenza/app-transport";
import { SlowSend } from "@cadenza/app-state";
import { noteServer } from "@cadenza/app-state/test/notes";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { unsentNotes } from "../../../app/keptNotes.ts";
import { forgetWords } from "../../../app/unsentWords.ts";
import { NoteSession, SAVE_AFTER_MS } from "./noteSession.ts";
import type { KeptNote } from "./noteSending.ts";
import type { NoteView } from "./noteView.ts";
import { startNote } from "./noteStart.ts";
import { paper } from "./test/paper.ts";

let ids = 0;

/** A new note whose server answers each save after `ms`, as `end` says. */
async function slowNote(ms: number, end: "takes" | "refuses" | "gone" = "takes") {
  const no = { status: 400, body: { error: { kind: "invalid", message: "the title is longer than 200 characters" } } };
  const server = noteServer((call) => (end === "refuses" && call.method === "POST" && call.path === "/api/v1/drafts" ? no : undefined));
  const client = createClient({
    fetch: async (...a) => {
      if (a[1]?.method === "POST") {
        await new Promise((r) => setTimeout(r, ms));
        if (end === "gone") throw new TypeError("network");
      }
      return server.fetch(...a);
    },
  });
  const p = paper("");
  const views: NoteView[] = [];
  const session = new NoteSession(
    { scope: "home", paper: p, show: (v) => views.push(v) },
    await startNote(client, "home", {}, () => `slow${++ids}`),
  );
  views.length = 0;
  const type = (text: string) => {
    p.value = text;
    session.changed();
  };
  const said = () => views.map((v) => v.status).filter((s, i, all) => s !== all[i - 1]);
  return { type, said, view: () => views.at(-1)! };
}

const bound = (real: Storage, k: string | symbol) => {
  const v: unknown = Reflect.get(real, k);
  return typeof v === "function" ? (v.bind(real) as unknown) : v;
};
const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);
const stored = () => unsentNotes<KeptNote>("home")[0]?.entry.kept.text.body;

beforeEach(() => {
  vi.useFakeTimers();
  forgetWords();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

describe("a save that takes long", () => {
  it.each([1000, 3000, 5000])("of %i ms says Saving…, then Saved, and nothing between", async (ms) => {
    const n = await slowNote(ms);
    n.type("Plan\nmilk");
    await pass(SAVE_AFTER_MS + ms + 500);
    expect(n.said()).toEqual(["saving", "saved"]);
  });

  it("of 8 seconds says once that the words are in this browser, then Saved", async () => {
    const n = await slowNote(8000);
    n.type("Plan\nmilk");
    await pass(SAVE_AFTER_MS + SlowSend.AFTER_MS);
    expect([n.view().status, stored()]).toEqual(["kept", "milk"]);
    await pass(2500);
    expect(n.said()).toEqual(["saving", "kept", "saved"]);
  });

  it("says Saving… for each word typed on, until this browser has that one too", async () => {
    const n = await slowNote(60_000);
    n.type("Plan\none");
    await pass(SAVE_AFTER_MS + SlowSend.AFTER_MS);
    n.type("Plan\none two");
    expect(n.view().status).toBe("saving");
    await pass(SAVE_AFTER_MS);
    expect([n.view().status, stored()]).toEqual(["kept", "one two"]);
  });

  it("never says so when this browser can't keep them", async () => {
    const n = await slowNote(60_000);
    const full = () => {
      throw new DOMException("full", "QuotaExceededError");
    };
    const real = localStorage;
    vi.stubGlobal("localStorage", new Proxy(real, { get: (_, k) => (k === "setItem" ? full : bound(real, k)) }));
    n.type("Plan\nmilk");
    await pass(20_000);
    expect(n.said()).toEqual(["saving"]);
  });

  it.each(["refuses", "gone"] as const)("says Not saved once the server %s", async (end) => {
    const n = await slowNote(8000, end);
    n.type("Plan\nmilk");
    await pass(SAVE_AFTER_MS + 8500);
    expect(n.said()).toEqual(["saving", "kept", "failed"]);
    expect(n.view().error).toBeTruthy();
  });
});
