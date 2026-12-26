import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RegistryDeps } from "./sourceModel.ts";

const WORK = { id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 };
const TOKEN = "cadenza.source-token.work.example";

/** Holds registry.ts back until a test lets it come, as on a slow connection. */
let arrive: () => void;
let asked = 0;

/** sources.ts as a page has it that has just opened: registry.ts has not loaded. */
async function newPage() {
  vi.resetModules();
  asked = 0;
  const gate = new Promise<void>((ok) => (arrive = ok));
  vi.doMock("./registry.ts", async (original) => {
    asked++;
    await gate;
    return original();
  });
  return import("./sources.ts");
}

function deps(over: Partial<RegistryDeps> = {}): RegistryDeps {
  const answer = async () => new Response(JSON.stringify({ items: [], events: [], last: 1, mode: "public" }));
  return { shelf: localStorage, tab: sessionStorage, fetch: answer, assign: () => {}, origin: "https://home.example", ...over };
}

/** Whether a promise has settled once everything already on its way has run. */
async function settled(p: Promise<unknown>): Promise<boolean> {
  let done = false;
  void p.then(() => (done = true));
  for (let i = 0; i < 20; i++) await Promise.resolve();
  return done;
}

beforeEach(() => {
  localStorage.clear();
  vi.stubGlobal("fetch", async () => new Response("{}"));
});

describe("before what talks to other servers has loaded", () => {
  it("does not load it, or wait for it, before somebody without other servers is signed in", async () => {
    const { Sources } = await newPage();
    const s = new Sources(deps());
    expect(await settled(s.ready())).toBe(true);
    s.setEnabled(true, "public");
    expect(s.getState()).toMatchObject({ enabled: true, homeMode: "public", homeName: "Home", sources: [] });
    expect(asked).toBe(0);
    s.start();
    await vi.waitFor(() => expect(asked).toBe(1));
  });

  it("loads it with the page and waits for it when this browser has other servers, so that none shows late", async () => {
    localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
    const { Sources } = await newPage();
    const s = new Sources(deps());
    const ready = s.ready();
    expect(await settled(ready)).toBe(false);
    arrive();
    await ready;
    s.setEnabled(true, "public");
    expect(s.getState().sources.map((v) => v.source.name)).toEqual(["Work"]);
  });

  it("loads it for a sign-out another server has not heard of", async () => {
    localStorage.setItem("cadenza.source-signouts", JSON.stringify([{ url: WORK.url, refresh: "r", since: 1 }]));
    const { Sources } = await newPage();
    expect(await settled(new Sources(deps()).ready())).toBe(false);
  });

  it("does what was asked meanwhile once it is there, in the same order", async () => {
    const { Sources } = await newPage();
    const s = new Sources(deps());
    let told = 0;
    s.subscribe(() => told++);
    s.setEnabled(true, "public");
    s.setAccount("ana");
    s.start();
    s.setAdding(true, "https://work.example");
    expect(s.getState()).toMatchObject({ adding: true, addingUrl: "https://work.example" });
    const before = told;
    arrive();
    await s.ready();
    expect(told).toBeGreaterThan(before);
    expect(s.getState()).toMatchObject({ enabled: true, homeMode: "public", adding: true, addingUrl: "https://work.example" });
    expect(s.full.current("ana")).toBe(true);
    s.stop();
  });

  it("forgets the other servers' sign-ins when the person signs out or leaves before it is there", async () => {
    for (const leave of ["resetSession", "forgetDevice"] as const) {
      localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
      localStorage.setItem(TOKEN, "ref1");
      const { Sources } = await newPage();
      const s = new Sources(deps());
      s.setEnabled(true, "public");
      s.setAccount("ana");
      s[leave]();
      arrive();
      await s.ready();
      expect(localStorage.getItem(TOKEN), leave).toBeNull();
      expect(s.full.listed(WORK.id, WORK.url), leave).toBe(leave === "resetSession");
    }
  });

  it("loads it when another tab adds a server", async () => {
    const { Sources } = await newPage();
    const s = new Sources(deps());
    s.setEnabled(true, "public");
    localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
    s.signedInElsewhere();
    arrive();
    await s.ready();
    expect(s.getState().sources).toHaveLength(1);
  });
});

it("loads registry.ts with every file that uses all of it", () => {
  const files = Object.entries(import.meta.glob<string>("../../**/*.{ts,tsx}", { query: "?raw", import: "default", eager: true }));
  const use = files.filter(([f, text]) => !/\.test\.tsx?$/.test(f) && /\bsources\.full\b/.test(text));
  expect(use.length).toBeGreaterThan(5);
  for (const [f, text] of use) expect(text, f).toMatch(/^import .*registry\.ts";$/m);
});
