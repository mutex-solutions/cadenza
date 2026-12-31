import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { enterSource, words } from "./unsentStore.ts";
import { forgetWords, hasUnsaved, hasUnsentNotes, HOME, markOf, signInAt } from "./unsentWords.ts";

const WORK = "work.example:8443";

beforeEach(() => {
  localStorage.clear();
  sessionStorage.clear();
});
afterEach(() => vi.unstubAllGlobals());

it("keeps words by source and kind, and forgets one source's without the others'", () => {
  words.keep(HOME, "answer", "q1", "home answer");
  words.keep(WORK, "answer", "q1", "work answer");
  words.keep(WORK, "draft", "s1", "work text");
  expect(words.all(WORK, "answer")).toEqual([["q1", "work answer"]]);
  const [home, work] = [markOf(HOME), markOf(WORK)];
  forgetWords(WORK);
  expect(words.all(WORK, "answer")).toEqual([]);
  expect(hasUnsaved()).toBe(false);
  expect(words.read(HOME, "answer", "q1")).toBe("home answer");
  expect(markOf(WORK)).not.toBe(work);
  forgetWords();
  expect(words.read(HOME, "answer", "q1")).toBeNull();
  expect(markOf(HOME)).not.toBe(home);
});

it("forgets what an older version kept in this tab with this server's words", () => {
  sessionStorage.setItem("cadenza.answer.q1", "old");
  forgetWords(WORK);
  expect(sessionStorage.getItem("cadenza.answer.q1")).toBe("old");
  forgetWords(HOME);
  expect(sessionStorage.getItem("cadenza.answer.q1")).toBeNull();
});

it.each([
  ["the same person", "ana", true],
  ["someone else", "ben", false],
  ["someone the server doesn't name", undefined, false],
])("signing in to another source again, %s: words are theirs only", (_name, next, kept) => {
  enterSource(WORK, "ana");
  words.keep(WORK, "answer", "q1", "Ana's note");
  enterSource(WORK, next);
  expect(words.read(WORK, "answer", "q1")).toBe(kept ? "Ana's note" : null);
  // Nor do they come back to the last one named after someone unknown was there.
  words.keep(WORK, "answer", "q2", "written now");
  enterSource(WORK, "ana");
  expect(words.read(WORK, "answer", "q2")).toBe(kept ? "written now" : null);
});

it("says so when the browser has no room, and never throws when it has no storage", () => {
  vi.stubGlobal("localStorage", {
    getItem: () => null,
    setItem: () => {
      throw new DOMException("full", "QuotaExceededError");
    },
    removeItem: () => undefined,
  });
  expect(words.keep(HOME, "draft", "s1", "text")).toBe(false);
  const before = markOf(HOME);
  forgetWords();
  expect(markOf(HOME)).not.toBe(before);
});

it("leaving one source doesn't stop what is being written in another", () => {
  const [home, work] = [markOf(HOME), markOf(WORK)];
  forgetWords(WORK);
  expect(markOf(HOME)).toBe(home);
  expect(markOf(WORK)).not.toBe(work);
});

it("marks words as forgotten before they go, so another tab that hears of it writes none back", () => {
  words.keep(HOME, "answer", "q1", "Ana's note");
  const marks: boolean[] = [];
  const real = localStorage;
  const noticing = {
    getItem: (k: string) => real.getItem(k),
    setItem: (k: string, v: string) => real.setItem(k, v),
    removeItem: (k: string) => {
      marks.push(real.getItem("cadenza.unsent-mark/") !== null);
      real.removeItem(k);
    },
  };
  vi.stubGlobal(
    "localStorage",
    new Proxy(noticing, { ownKeys: () => Object.keys(real), getOwnPropertyDescriptor: () => ({ enumerable: true, configurable: true }) }),
  );
  forgetWords();
  expect(marks).toContain(true);
  expect(marks).not.toContain(false);
});

it.each(["answer", "draft", "note"] as const)(
  "%s: what was written under an earlier sign-in is never read, and goes when the next person leaves",
  (kind) => {
    const mark = markOf(WORK);
    words.keep(WORK, kind, "k1", '{"note":"Ana"}');
    const text = localStorage.getItem(words.nameOf(WORK, kind, "k1")) ?? "";
    forgetWords(WORK);
    // A tab of Ana's that was about to write does so only now.
    expect(words.keep(WORK, kind, "k1", '{"note":"Ana"}', signInAt(mark))).toBe(false);
    expect(localStorage.getItem(words.nameOf(WORK, kind, "k1"))).toBeNull();
    // One that wrote at the same moment.
    localStorage.setItem(words.nameOf(WORK, kind, "k1"), text);
    expect(words.read(WORK, kind, "k1")).toBeNull();
    expect(words.all(WORK, kind)).toEqual([]);
    expect([hasUnsaved(), hasUnsentNotes()]).toEqual([false, false]);
    words.drop(WORK, kind, "k1");
    expect(localStorage.getItem(words.nameOf(WORK, kind, "k1"))).toBe(text);
    forgetWords(WORK);
    expect(localStorage.getItem(words.nameOf(WORK, kind, "k1"))).toBeNull();
    expect(words.keep(WORK, kind, "k1", '{"note":"Ben"}')).toBe(true);
    expect(words.all(WORK, kind)).toEqual([["k1", '{"note":"Ben"}']]);
  },
);

it("reads what the version before this one kept, which names no sign-in", () => {
  forgetWords();
  localStorage.setItem(words.nameOf(HOME, "note", "k1"), '{"note":"mine"}');
  expect(words.read(HOME, "note", "k1")).toBe('{"note":"mine"}');
});

it("a full browser still notes that everything was forgotten, once there is room", () => {
  words.keep(HOME, "answer", "q1", "{}");
  const mark = signInAt(markOf(HOME));
  const real = localStorage;
  const full = {
    getItem: (k: string) => real.getItem(k),
    setItem(k: string, v: string) {
      if (Object.keys(real).length) throw new DOMException("full", "QuotaExceededError");
      real.setItem(k, v);
    },
    removeItem: (k: string) => real.removeItem(k),
  };
  vi.stubGlobal(
    "localStorage",
    new Proxy(full, { ownKeys: () => Object.keys(real), getOwnPropertyDescriptor: () => ({ enumerable: true, configurable: true }) }),
  );
  forgetWords();
  expect(signInAt(markOf(HOME))).not.toBe(mark);
});

it("a tab that read an earlier sign-in's answer doesn't delete what was written since", () => {
  words.keep(HOME, "answer", "q1", '{"text":"old words"}');
  const real = localStorage;
  const name = words.nameOf(HOME, "answer", "q1");
  let first = true;
  const getItem = (k: string) => {
    const text = real.getItem(k);
    if (first && k === name) {
      first = false;
      // Another tab, between this one's read and what it does next.
      forgetWords();
      expect(words.keep(HOME, "answer", "q1", '{"text":"new words"}')).toBe(true);
    }
    return text;
  };
  vi.stubGlobal(
    "localStorage",
    new Proxy(real, {
      get(_, k) {
        if (k === "getItem") return getItem;
        const v: unknown = Reflect.get(real, k);
        return typeof v === "function" ? (v.bind(real) as unknown) : v;
      },
    }),
  );
  words.read(HOME, "answer", "q1");
  expect(first).toBe(false);
  expect(words.read(HOME, "answer", "q1")).toBe('{"text":"new words"}');
});

it("words that name a sign-in are neither read nor written over while the browser can't say who is signed in", () => {
  // Written before anybody signed out here, so before there was a mark.
  words.keep(HOME, "answer", "q1", '{"text":"Ana"}');
  const name = words.nameOf(HOME, "answer", "q1");
  const text = localStorage.getItem(name) ?? "";
  forgetWords();
  localStorage.setItem(name, text);
  const real = localStorage;
  const getItem = (k: string) => {
    if (k.startsWith("cadenza.unsent-mark/")) throw new DOMException("busy", "UnknownError");
    return real.getItem(k);
  };
  const get = (_: Storage, k: string | symbol) => {
    if (k === "getItem") return getItem;
    const v: unknown = Reflect.get(real, k);
    return typeof v === "function" ? (v.bind(real) as unknown) : v;
  };
  vi.stubGlobal("localStorage", new Proxy(real, { get }));
  expect(words.read(HOME, "answer", "q1")).toBeNull();
  expect(words.all(HOME, "answer")).toEqual([]);
  expect(words.keep(HOME, "answer", "q1", '{"text":"Ben"}')).toBe(false);
  expect(real.getItem(name)).toBe(text);
});
