// One form in several tabs of a browser without locks: a page opened over plain http, e.g. from a server at home.
import { beforeEach, describe, expect, it, vi } from "vitest";
import { forgetWords, HOME } from "../../app/unsentWords.ts";

describe("in two tabs without locks (plain http)", () => {
  /** Another tab: its own copy of the app and its own session storage. */
  async function tab() {
    vi.resetModules();
    const { claimForm } = await import("./keptForm.ts");
    const mine = new Map<string, string>();
    /** Runs f in this tab. */
    const here = async <T>(f: () => T | Promise<T>): Promise<T> => {
      const before = Object.entries({ ...sessionStorage });
      sessionStorage.clear();
      for (const [k, v] of mine) sessionStorage.setItem(k, v);
      const out = await f();
      mine.clear();
      for (const [k, v] of Object.entries({ ...sessionStorage })) mine.set(k, v);
      sessionStorage.clear();
      for (const [k, v] of before) sessionStorage.setItem(k, v);
      return out;
    };
    const page = new Set<() => void>();
    const openForm = () =>
      here(async () => {
        const add = vi.spyOn(window, "addEventListener");
        const form = await claimForm(HOME, "page/block/week-card");
        for (const [kind, f] of add.mock.calls) if (kind === "pagehide") page.add(() => (f as (e: Event) => void)(new Event(kind)));
        add.mockRestore();
        return form;
      });
    const closing = () => page.forEach((f) => f());
    return { mine, here, openForm, closing };
  }
  type Tab = Awaited<ReturnType<typeof tab>>;
  /** The same tab, loaded again: its session storage stays, and the app starts anew. */
  async function reload(old: Tab): Promise<Tab> {
    old.closing();
    const next = await tab();
    for (const [k, v] of old.mine) next.mine.set(k, v);
    return next;
  }
  const FIELDS = [{ name: "day", type: "text" }];
  const write = (t: Tab, form: Awaited<ReturnType<Tab["openForm"]>>, day: string) => t.here(() => form.keep({ values: { day } }));
  const dayIn = async (t: Tab) => (await t.openForm()).read(FIELDS)?.values.day;
  beforeEach(() => sessionStorage.clear());

  it("each keeps its own words through a reload", async () => {
    expect(navigator.locks ?? undefined).toBeUndefined();
    const a = await tab();
    await write(a, await a.openForm(), "Saturday");
    const b = await tab();
    const inB = await b.openForm();
    expect(inB.read(FIELDS)).toBeUndefined();
    await write(b, inB, "Sunday");
    const again = await reload(a);
    expect(await dayIn(again)).toBe("Saturday");
    expect(await dayIn(await reload(b))).toBe("Sunday");
  });

  it("a tab that is loaded again keeps its words also when another one took them meanwhile", async () => {
    const a = await tab();
    await write(a, await a.openForm(), "Saturday");
    a.closing();
    const b = await tab();
    const inB = await b.openForm();
    expect(inB.read(FIELDS)?.values.day).toBe("Saturday");
    await write(b, inB, "Sunday");
    const again = await reload(a);
    expect(await dayIn(again)).toBe("Saturday");
    expect(await dayIn(await reload(b))).toBe("Sunday");
  });

  it("a copy of a tab goes on beside it", async () => {
    const a = await tab();
    const inA = await a.openForm();
    await write(a, inA, "Saturday");
    const copy = await tab();
    for (const [k, v] of a.mine) copy.mine.set(k, v);
    const inCopy = await copy.openForm();
    expect(inCopy.read(FIELDS)?.values.day).toBe("Saturday");
    await write(copy, inCopy, "Sunday");
    await write(a, inA, "Friday");
    expect(await dayIn(await reload(a))).toBe("Friday");
    expect(await dayIn(await reload(copy))).toBe("Sunday");
  });

  it("offers the words of a closed tab, and those an earlier version of the app kept", async () => {
    const a = await tab();
    await write(a, await a.openForm(), "Saturday");
    expect(await dayIn(await tab())).toBeUndefined();
    a.closing();
    const b = await tab();
    const inB = await b.openForm();
    expect(inB.read(FIELDS)?.values.day).toBe("Saturday");
    inB.end();
    expect(await dayIn(await tab())).toBeUndefined();
    (await import("./keptForm.ts")).keptForm(HOME, "page/block/week-card").keep({ values: { day: "Friday" } });
    expect(await dayIn(await tab())).toBe("Friday");
  });

  it("forgets the tab's own copy when the person signs out", async () => {
    const a = await tab();
    await write(a, await a.openForm(), "Saturday");
    forgetWords();
    const next = await reload(a);
    expect(await dayIn(next)).toBeUndefined();
    expect([...next.mine.values(), ...Object.values({ ...localStorage })].join()).not.toContain("Saturday");
  });
});
