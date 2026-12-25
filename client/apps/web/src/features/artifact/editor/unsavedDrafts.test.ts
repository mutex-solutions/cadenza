// Canvas text kept by this browser, as the page that typed it is closed and another opens, next to other tabs.
import { createClient } from "@cadenza/app-transport";
import { afterEach, beforeEach, expect, it, vi } from "vitest";

const client = createClient();

/** A page as it opens: nothing in memory, the browser's storage as it is. */
async function page() {
  vi.resetModules();
  const m = await import("./unsavedDrafts.ts");
  const { DraftHold } = await import("@cadenza/app-state");
  const draft = (body: string) => ({ content: { title: "", body, files: [] }, hold: new DraftHold(client) });
  return {
    ...m,
    /** An editor with text that is not saved; returns its owner. */
    typing(body: string, source?: string) {
      const owner = m.draftOwner(source);
      m.shelveUnsaved(owner, m.newSlot(), "new", draft(body));
      return owner;
    },
    draft,
    async reopen(source?: string) {
      const owner = m.draftOwner(source);
      await m.lookElsewhere();
      return m.takeUnsaved(owner, "new", client);
    },
  };
}

const kept = () => Object.keys(localStorage).filter((k) => k.includes("/draft/"));

/** The browser's locks, shared by its pages. */
function locks() {
  const held = new Set<string>();
  const request = async (name: string, f: () => Promise<unknown> | undefined) => {
    held.add(name);
    await f();
    held.delete(name);
  };
  const query = async () => ({ held: [...held].map((name) => ({ name })), pending: [] });
  vi.stubGlobal("navigator", Object.create(navigator, { locks: { value: { request, query } } }));
}

beforeEach(() => localStorage.clear());
afterEach(() => vi.unstubAllGlobals());

it("text not saved is there when the browser opens again, only in its own source, until it is saved", async () => {
  (await page()).typing("half a plan");
  const next = await page();
  expect(await next.reopen("work.example")).toBeUndefined();
  const back = await next.reopen();
  expect(back?.content.body).toBe("half a plan");
  expect(kept()).toHaveLength(1);
  next.doneWithUnsaved(next.draftOwner(), back?.slot ?? "");
  expect(kept()).toEqual([]);
});

it("signing out in one tab drops it in the others, and their open editors write nothing back", async () => {
  const other = await page();
  const owner = other.typing("Ana's words");
  other.keepUnsaved(owner, "d:d1", { ...other.draft("Ana's closed text"), error: null });
  const { forgetWords } = await page().then(() => import("../../../app/unsentWords.ts"));
  forgetWords();
  expect(other.isHere(owner)).toBe(false);
  expect(other.shelveUnsaved(owner, "s1", "new", other.draft("Ana's late words"))).toBe(false);
  expect(other.keepUnsaved(owner, "new", { ...other.draft("Ana's late words"), error: null })).toBe(false);
  expect(other.takeUnsaved(other.draftOwner(), "d:d1", client)).toBeUndefined();
  expect(kept()).toEqual([]);
});

it("text another tab still has open is left to it, and is free once that tab closes", async () => {
  locks();
  const first = await page();
  first.typing("being typed");
  const [slot] = kept().map((k) => k.split("/").at(-1) ?? "");
  const second = await page();
  expect(await second.reopen()).toBeUndefined();
  first.keepUnsaved(first.draftOwner(), "new", { ...first.draft("being typed"), error: null }, slot);
  await Promise.resolve();
  expect((await second.reopen())?.content.body).toBe("being typed");
});

it("without room in the browser it is kept while the page is open", async () => {
  vi.stubGlobal("localStorage", {
    getItem: () => null,
    setItem: () => {
      throw new DOMException("full", "QuotaExceededError");
    },
    removeItem: () => undefined,
  });
  const p = await page();
  p.keepUnsaved(p.draftOwner(), "new", { ...p.draft("no room"), error: null });
  expect((await p.reopen())?.content.body).toBe("no room");
});
