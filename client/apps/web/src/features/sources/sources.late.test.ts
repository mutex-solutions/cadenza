import { beforeEach, describe, expect, it, vi } from "vitest";
import type { RegistryDeps } from "./sourceModel.ts";
import type { Sources } from "./sources.ts";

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

  it("names the servers in the list for the page's policy, so that their pictures load, and forgets them with it", async () => {
    const named = () => decodeURIComponent(document.cookie).includes(WORK.url);
    localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
    const { Sources } = await newPage();
    const s = new Sources(deps());
    arrive();
    await s.ready();
    s.setAccount("mine");
    s.setEnabled(true, "public");
    expect(named()).toBe(true);
    s.setAccount("theirs");
    expect(named()).toBe(false);
  });

  it("loads it for a sign-out another server has not heard of", async () => {
    localStorage.setItem("cadenza.source-signouts", JSON.stringify([{ url: WORK.url, refresh: "r", since: 1 }]));
    const { Sources } = await newPage();
    expect(await settled(new Sources(deps()).ready())).toBe(false);
  });

  it("drops the sign-outs one account still owed when another signs in, and keeps them for the same one", async () => {
    const owed = JSON.stringify([{ url: WORK.url, refresh: "r", since: 1 }]);
    localStorage.setItem("cadenza.source-account", "ana");
    localStorage.setItem("cadenza.source-signouts", owed);
    const { Sources } = await newPage();
    const s = new Sources(deps());
    s.setAccount("ana");
    expect(localStorage.getItem("cadenza.source-signouts")).toBe(owed);
    s.setAccount("ben");
    expect(localStorage.getItem("cadenza.source-signouts")).toBeNull();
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

  // A tab left at sign-in never loads it. When it does load, the sign-ins it finds may be of somebody who came since.
  it.each([
    ["signing out", (s: Sources) => s.resetSession()],
    ["forgetting the device", (s: Sources) => s.forgetDevice()],
    ["a server that allowed no others", (s: Sources) => s.setEnabled(false)],
    ["signing in as somebody else", (s: Sources) => s.setAccount("ana")],
  ])("%s there leaves a sign-in made since in another tab alone", async (_, before) => {
    localStorage.setItem("cadenza.source-account", "somebody");
    const { Sources } = await newPage();
    const s = new Sources(deps());
    before(s);
    // The other tab: Ben signs in and adds a server.
    localStorage.setItem("cadenza.source-account", "ben");
    localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
    localStorage.setItem(TOKEN, "bens");
    s.signedInElsewhere();
    arrive();
    await s.ready();
    expect(localStorage.getItem(TOKEN)).toBe("bens");
    expect(s.full.listed(WORK.id, WORK.url)).toBe(true);
    expect(localStorage.getItem("cadenza.source-account")).toBe("ben");
  });

  it("ends the sign-ins there are at once, and tells their servers when it is there", async () => {
    localStorage.setItem("cadenza.sources", JSON.stringify([WORK]));
    localStorage.setItem(TOKEN, "ref1");
    localStorage.setItem("cadenza.source-token.orphan.example", "ref2");
    const sent: string[] = [];
    const net = async (input: RequestInfo | URL, init?: RequestInit) => {
      sent.push(`${String(input)} ${String(init?.body ?? "")}`);
      return new Response(JSON.stringify({ access_token: "acc", refresh_token: "ref3", expires_in: 900 }));
    };
    const { Sources } = await newPage();
    const s = new Sources(deps({ fetch: net }));
    s.resetSession();
    expect(Object.keys(localStorage).filter((k) => k.startsWith("cadenza.source-token."))).toEqual([]);
    expect(sent).toEqual([]);
    arrive();
    await vi.waitFor(() => expect(sent.some((c) => c.startsWith("https://work.example/api/v1/auth/logout"))).toBe(true));
    expect(sent[0]).toContain("ref1");
    await vi.waitFor(() => expect(localStorage.getItem("cadenza.source-signouts")).toBeNull());
  });

  it("notes no sign-out for an address it would never talk to", async () => {
    localStorage.setItem("cadenza.sources", JSON.stringify([{ ...WORK, url: "http://work.example" }]));
    localStorage.setItem(TOKEN, "ref1");
    const { Sources } = await newPage();
    new Sources(deps()).resetSession();
    expect(localStorage.getItem(TOKEN)).toBeNull();
    expect(localStorage.getItem("cadenza.source-signouts")).toBeNull();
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
