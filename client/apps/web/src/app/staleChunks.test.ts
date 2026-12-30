import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const ENTRY = "/assets/index-one.js";
const page = (entry: string) => `<script type="module" src="${entry}"></script><div id="root"></div><script src="/config.js"></script>`;
const gone = () => Promise.reject(new TypeError("Failed to fetch dynamically imported module"));

/** What the server answers when asked for the app's page; null when it can't be reached. */
let answer: string | null;
const asked = vi.fn(async () => {
  if (answer === null) throw new TypeError("Failed to fetch");
  return new Response(answer);
});
const reload = vi.fn();

const listen = window.addEventListener.bind(window);

/** The module as a page that just loaded has it. */
async function freshPage() {
  vi.resetModules();
  const { watchStaleChunks, untilLoaded } = await import("./staleChunks.ts");
  const stop = new AbortController();
  vi.spyOn(window, "addEventListener").mockImplementation((type: string, f: EventListenerOrEventListenerObject) =>
    listen(type, f, { signal: stop.signal }),
  );
  watchStaleChunks();
  leave.push(() => stop.abort());
  return untilLoaded;
}
const leave: (() => void)[] = [];

const pass = (ms: number) => vi.advanceTimersByTimeAsync(ms);

beforeEach(() => {
  vi.useFakeTimers();
  vi.stubGlobal("fetch", asked);
  vi.spyOn(location, "reload").mockImplementation(reload);
  // Parsed apart from the page, or happy-dom would try to load the script.
  const built = new DOMParser().parseFromString(page(ENTRY), "text/html");
  vi.spyOn(document, "querySelector").mockImplementation((q: string) => built.querySelector(q));
  answer = page(ENTRY);
});

afterEach(() => {
  leave.splice(0).forEach((f) => f());
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  asked.mockClear();
  reload.mockClear();
});

it("reads the server's page as text only, for a page for keys lets nothing be made of text", async () => {
  const untilLoaded = await freshPage();
  vi.stubGlobal(
    "DOMParser",
    class {
      parseFromString = () => {
        throw new TypeError("This document requires 'TrustedHTML' assignment.");
      };
    },
  );
  const load = vi
    .fn(gone)
    .mockImplementationOnce(gone)
    .mockResolvedValue("screen" as never);
  const got = vi.fn();
  void untilLoaded(load).then(got);
  await pass(100);
  expect(got).toHaveBeenCalledWith("screen");
});

describe("a script that can't be loaded while the server is down", () => {
  it("is asked for again once the server answers, without a reload", async () => {
    const untilLoaded = await freshPage();
    answer = null;
    const load = vi.fn(gone);
    const got = vi.fn();
    void untilLoaded<string>(load).then(got);
    await pass(60_000);
    expect(load).toHaveBeenCalledTimes(1);
    expect(asked.mock.calls.length).toBeLessThanOrEqual(10);
    answer = page(ENTRY);
    load.mockResolvedValue("screen" as never);
    await pass(15_000);
    expect(got).toHaveBeenCalledWith("screen");
    expect(reload).not.toHaveBeenCalled();
  });

  it("is said too when the browser leaves it waiting without an error, as WebKit does", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    let come = (_: string) => {};
    const got = vi.fn();
    void untilLoaded(() => new Promise<string>((r) => (come = r))).then(got);
    // Slow, but the server is there: nothing to say.
    await pass(3_000);
    expect(getTrouble()).toBeNull();
    answer = null;
    await pass(3_000);
    expect(getTrouble()).toBe("away");
    come("screen");
    await pass(0);
    expect(got).toHaveBeenCalledWith("screen");
    expect(getTrouble()).toBeNull();
  });

  it("is said within 5 seconds when the question to the server is left waiting too", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    let reply = (_: Response) => {};
    asked.mockImplementationOnce(() => new Promise<Response>((r) => (reply = r)));
    void untilLoaded(() => new Promise(() => {}));
    await pass(4_900);
    expect(getTrouble()).toBe("away");
    reply(new Response(page(ENTRY)));
    await pass(0);
    expect(getTrouble()).toBeNull();
  });

  it("isn't said while other files still arrive, as on a slow connection", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    let arrive = (_: Partial<PerformanceResourceTiming>) => {};
    class Arrivals {
      constructor(seen: (list: { getEntries: () => unknown[] }) => void) {
        arrive = (entry) => seen({ getEntries: () => [entry] });
      }
      observe() {}
      disconnect() {}
    }
    vi.stubGlobal("PerformanceObserver", Arrivals);
    let reply = (_: Response) => {};
    asked.mockImplementationOnce(() => new Promise<Response>((r) => (reply = r)));
    void untilLoaded(() => new Promise(() => {}));
    // The question is asked after 2 s and waits behind the files; one of them arrives 1.5 s later.
    await pass(3_500);
    arrive({ name: `${location.origin}/assets/one.js`, responseStart: 3_400 });
    await pass(1_000);
    // What failed, or came from another address, says nothing of the server.
    arrive({ name: `${location.origin}/assets/two.js`, responseStart: 0 });
    arrive({ name: "https://other.example/three.js", responseStart: 4_400 });
    await pass(900);
    expect(getTrouble()).toBeNull();
    await pass(200);
    expect(getTrouble()).toBe("away");
    reply(new Response(page(ENTRY)));
    await pass(0);
    expect(getTrouble()).toBeNull();
  });

  it("isn't said for a part that loads by itself", async () => {
    await freshPage();
    const { getTrouble, quietly } = await import("./staleChunks.ts");
    answer = null;
    void quietly(() => new Promise(() => {}));
    await pass(10_000);
    expect(getTrouble()).toBeNull();
    expect(asked).not.toHaveBeenCalled();
  });

  /** Never answers the first time, as WebKit leaves a file asked for while the server goes away. */
  const hangsOnce = () => vi.fn(async () => "screen").mockImplementationOnce(() => new Promise(() => {}));

  it("is asked for again when the server is back though it never failed, and nothing is asked after that", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    answer = null;
    const load = hangsOnce();
    const got = vi.fn();
    void untilLoaded(load).then(got);
    await pass(5_000);
    expect(getTrouble()).toBe("away");
    answer = page(ENTRY);
    await pass(15_000);
    expect(got).toHaveBeenCalledWith("screen");
    expect(load).toHaveBeenCalledTimes(2);
    expect(getTrouble()).toBeNull();
    asked.mockClear();
    await pass(60_000);
    expect(asked).not.toHaveBeenCalled();
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads the page, or leaves that to who typed, when it never failed and the server has another build", async () => {
    for (const typed of [false, true]) {
      const untilLoaded = await freshPage();
      const { getTrouble, keepPage } = await import("./staleChunks.ts");
      if (typed) keepPage();
      answer = null;
      void untilLoaded(() => new Promise(() => {}));
      await pass(5_000);
      answer = page("/assets/index-two.js");
      await pass(15_000);
      expect(getTrouble()).toBe(typed ? "reload" : null);
      expect(reload).toHaveBeenCalledTimes(1);
      asked.mockClear();
      await pass(60_000);
      expect(asked).not.toHaveBeenCalled();
    }
  });

  it("doesn't ask the server for ever when it never comes, though the server is there", async () => {
    const untilLoaded = await freshPage();
    void untilLoaded(() => new Promise(() => {}));
    await pass(50_000);
    expect(reload).not.toHaveBeenCalled();
    await pass(40_000);
    expect(reload).toHaveBeenCalledTimes(1);
    asked.mockClear();
    await pass(60_000);
    expect(asked).not.toHaveBeenCalled();
  });

  it("is still taken when the first request answers after all", async () => {
    const untilLoaded = await freshPage();
    let come = (_: string) => {};
    const load = vi.fn(() => new Promise<string>(() => {})).mockImplementationOnce(() => new Promise((r) => (come = r)));
    const got = vi.fn();
    answer = null;
    void untilLoaded(load).then(got);
    await pass(3_000);
    answer = page(ENTRY);
    await pass(5_000);
    expect(load).toHaveBeenCalledTimes(2);
    come("late");
    await pass(0);
    expect(got).toHaveBeenCalledWith("late");
  });

  it.each([
    ["in its own place", false, null],
    ["in the shared message", true, "away"],
  ])("is said %s once somebody asks for a part that hangs, and the part comes", async (_, shared, trouble) => {
    const untilLoaded = await freshPage();
    const { byItself, getServer, getTrouble } = await import("./staleChunks.ts");
    const part = byItself(shared);
    const load = hangsOnce();
    const got = vi.fn();
    answer = null;
    void untilLoaded(load, part).then(got);
    await pass(10_000);
    expect(asked).not.toHaveBeenCalled();
    part.ask();
    await pass(3_000);
    expect(getServer()).toBe("away");
    expect(getTrouble()).toBe(trouble);
    answer = page(ENTRY);
    await pass(15_000);
    expect(got).toHaveBeenCalledWith("screen");
    expect(getServer()).toBeNull();
    expect(getTrouble()).toBeNull();
  });

  it("is said of a part that failed too, once somebody asks for it", async () => {
    const untilLoaded = await freshPage();
    const { byItself, getTrouble } = await import("./staleChunks.ts");
    const part = byItself(true);
    answer = null;
    void untilLoaded(gone, part);
    await pass(3_000);
    expect(getTrouble()).toBeNull();
    part.ask();
    await pass(0);
    expect(getTrouble()).toBe("away");
  });

  it("brings a part nobody can ask for as well, when the server is back for something else", async () => {
    const untilLoaded = await freshPage();
    const { quietly } = await import("./staleChunks.ts");
    const got = vi.fn();
    answer = null;
    void quietly(hangsOnce()).then(got);
    void untilLoaded(hangsOnce());
    await pass(3_000);
    answer = page(ENTRY);
    await pass(5_000);
    expect(got).toHaveBeenCalledWith("screen");
  });

  it("does not mistake a slow answer for recovery or keep loading the same file", async () => {
    const untilLoaded = await freshPage();
    vi.stubGlobal("fetch", () => new Promise((resolve) => setTimeout(() => resolve(new Response(page(ENTRY))), 3000)));
    const load = vi.fn(() => new Promise(() => {}));
    void untilLoaded(load);
    await pass(50_000);
    expect(load).toHaveBeenCalledTimes(1);
    await pass(190_000);
    expect(load).toHaveBeenCalledTimes(2);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("does not start another download on each recovery when the retry also hangs", async () => {
    const untilLoaded = await freshPage();
    let probes = 0;
    vi.stubGlobal("fetch", async () => {
      if (++probes % 3 === 1) throw new TypeError("offline");
      return new Response(page(ENTRY));
    });
    const load = vi.fn(() => new Promise(() => {}));
    void untilLoaded(load);
    await pass(240_000);
    expect(load).toHaveBeenCalledTimes(2);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("cancels an unanswered check when the last file comes", async () => {
    const untilLoaded = await freshPage();
    let check: AbortSignal | undefined;
    vi.stubGlobal("fetch", (_url: string, options: RequestInit) => {
      check = options.signal ?? undefined;
      return new Promise(() => {});
    });
    void untilLoaded(() => new Promise<void>((resolve) => setTimeout(resolve, 2500)));
    await pass(3000);
    expect(check?.aborted).toBe(true);
    await pass(10_000);
    expect((await import("./staleChunks.ts")).getServer()).toBeNull();
  });

  it("drops a failed screen's notice when only a background file still waits", async () => {
    const untilLoaded = await freshPage();
    const { quietly, getTrouble, getServer } = await import("./staleChunks.ts");
    answer = null;
    const screen = new AbortController();
    void quietly(gone);
    void untilLoaded(gone, undefined, screen.signal).catch(() => {});
    await pass(100);
    expect(getTrouble()).toBe("away");
    screen.abort();
    await pass(0);
    expect(getTrouble()).toBeNull();
    expect(getServer()).toBe("away");
  });

  it("does not start checking again if an abandoned import eventually fails", async () => {
    const untilLoaded = await freshPage();
    const screen = new AbortController();
    let refuse!: (reason: Error) => void;
    void untilLoaded(() => new Promise((_, reject) => (refuse = reject)), undefined, screen.signal).catch(() => {});
    await pass(100);
    screen.abort();
    await pass(0);
    const payload = new TypeError("Importing a module script failed.");
    window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload }));
    refuse(payload);
    await pass(5000);
    expect(asked).not.toHaveBeenCalled();
  });

  it("stops checking a missing server as soon as the last file comes", async () => {
    const untilLoaded = await freshPage();
    answer = null;
    const file = (ms: number) => new Promise<void>((resolve) => setTimeout(resolve, ms));
    void untilLoaded(() => file(3500));
    void untilLoaded(() => file(4500));
    await pass(4500);
    expect((await import("./staleChunks.ts")).getServer()).toBeNull();
    asked.mockClear();
    await pass(120_000);
    expect(asked).not.toHaveBeenCalled();
  });

  it.each([0, 1])("uses a library part that arrives after both waits, request %i", async (which) => {
    const untilLoaded = await freshPage();
    const { byItself } = await import("./staleChunks.ts");
    const finish: ((value: string) => void)[] = [];
    const got = vi.fn();
    void untilLoaded(() => new Promise<string>((resolve) => finish.push(resolve)), byItself()).then(got);
    await pass(75_000);
    expect(finish).toHaveLength(2);
    finish[which]!("Filter and Group");
    await pass(105_000);
    expect(got).toHaveBeenCalledExactlyOnceWith("Filter and Group");
    expect(reload).not.toHaveBeenCalled();
  });

  it("waits on while a proxy answers in the server's place", async () => {
    const untilLoaded = await freshPage();
    asked
      .mockResolvedValueOnce(new Response("Bad gateway", { status: 502 }))
      .mockResolvedValueOnce(new Response("<h1>Sign in to the Wi-Fi</h1>"))
      .mockResolvedValueOnce(new Response('<div id="root"></div><script type="module" src="/assets/index-proxy.js"></script>'));
    const load = vi.fn(gone);
    const got = vi.fn();
    void untilLoaded<string>(load).then(got);
    // Asked at once, after 1 s and after 3 s; the next time is after 7 s.
    await pass(6_000);
    expect(asked).toHaveBeenCalledTimes(3);
    expect(load).toHaveBeenCalledTimes(1);
    load.mockResolvedValue("screen" as never);
    await pass(1_000);
    expect(got).toHaveBeenCalledWith("screen");
    expect(reload).not.toHaveBeenCalled();
  });

  it.each([
    "'text/html' is not a valid JavaScript MIME type for module script 'https://cadenza.example/assets/KeysHelp.js'.",
    "Cross-origin script load denied by Cross-Origin Resource Sharing policy.",
  ])("waits too when WebKit says: %s", async (message) => {
    const untilLoaded = await freshPage();
    answer = null;
    const load = vi.fn(async () => "screen").mockRejectedValueOnce(new TypeError(message));
    const got = vi.fn();
    void untilLoaded(load).then(got);
    await pass(500);
    expect(load).toHaveBeenCalledTimes(1);
    answer = page(ENTRY);
    await pass(1_000);
    expect(got).toHaveBeenCalledWith("screen");
  });

  it.each([
    [404, "away"], // Traefik, while the server restarts
    [502, "away"],
    [200, "elsewhere"],
    [403, "elsewhere"],
  ])("says what a proxy's page with status %i means: %s", async (status, trouble) => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    asked.mockResolvedValueOnce(new Response("<h1>Not Cadenza</h1>", { status }));
    void untilLoaded(gone);
    await pass(500);
    expect(getTrouble()).toBe(trouble);
  });

  it("isn't promised back when a proxy sends the page somewhere else", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    // What fetch gives for a redirect it doesn't follow; the constructor can't make one.
    asked.mockResolvedValueOnce({ type: "opaqueredirect", ok: false, status: 0, text: async () => "" } as Response);
    const load = vi.fn(async () => "screen").mockRejectedValueOnce(new TypeError("Importing a module script failed."));
    const got = vi.fn();
    void untilLoaded(load).then(got);
    await pass(500);
    expect(asked).toHaveBeenCalledWith("/", expect.objectContaining({ redirect: "manual" }));
    expect(getTrouble()).toBe("elsewhere");
    await pass(1_000);
    expect(got).toHaveBeenCalledWith("screen");
    expect(getTrouble()).toBeNull();
    expect(reload).not.toHaveBeenCalled();
  });

  it("is asked for once more before a reload, when it failed for a moment", async () => {
    const untilLoaded = await freshPage();
    const load = vi.fn(async () => "screen").mockRejectedValueOnce(new TypeError("Importing a module script failed."));
    await expect(untilLoaded(load)).resolves.toBe("screen");
    expect(reload).not.toHaveBeenCalled();
  });

  it("asks for the scripts again, past a proxy's page the browser kept, before it reloads", async () => {
    const untilLoaded = await freshPage();
    const file = "https://cadenza.example/assets/ArtifactPage.js";
    const early = "https://cadenza.example/assets/BackBar.js";
    vi.spyOn(document, "querySelectorAll").mockReturnValue([{ href: early }] as never);
    const kept = new Set([file, early]);
    vi.stubGlobal("fetch", async (url: string, how?: RequestInit) => {
      if (url === "/") return new Response(page(ENTRY));
      if (how?.cache === "reload") kept.delete(url);
      return new Response("", { headers: { "content-type": kept.has(url) ? "text/html; charset=utf-8" : "text/javascript" } });
    });
    const load = vi.fn(async () => {
      if (kept.size) throw new TypeError(`'text/html' is not a valid JavaScript MIME type for module script '${file}'.`);
      return "screen";
    });
    await expect(untilLoaded(load)).resolves.toBe("screen");
    expect(load).toHaveBeenCalledTimes(3);
    expect(reload).not.toHaveBeenCalled();
  });

  it("finishes replacing a shared script once before any of its screens import it again", async () => {
    const untilLoaded = await freshPage();
    const file = "https://cadenza.example/assets/Shared.js";
    vi.spyOn(document, "querySelectorAll").mockReturnValue([{ href: file }] as never);
    let ready = false;
    const get = vi.fn(async () => {
      const body = new ReadableStream(
        {
          pull(controller) {
            ready = true;
            controller.close();
          },
        },
        { highWaterMark: 0 },
      );
      return new Response(body, { headers: { "content-type": "text/javascript" } });
    });
    vi.stubGlobal("fetch", (url: string) => (url === "/" ? asked() : get()));
    const load = async () => {
      if (!ready) throw new TypeError(`'text/html' is not a valid JavaScript MIME type for module script '${file}'.`);
      return "screen";
    };
    const both = Promise.all([untilLoaded(load), untilLoaded(load)]);
    await pass(0);
    expect(get).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
    await expect(both).resolves.toEqual(["screen", "screen"]);
  });

  it("leaves a script the browser has right as it is", async () => {
    const untilLoaded = await freshPage();
    vi.spyOn(document, "querySelectorAll").mockReturnValue([{ href: "https://cadenza.example/assets/BackBar.js" }] as never);
    const how: (string | undefined)[] = [];
    vi.stubGlobal("fetch", async (url: string, init?: RequestInit) => {
      if (url !== "/") how.push(init?.cache);
      return new Response(url === "/" ? page(ENTRY) : "", { headers: { "content-type": "text/javascript" } });
    });
    void untilLoaded(gone);
    await pass(0);
    expect(how).toEqual(["force-cache"]);
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("asks once for all the scripts that wait", async () => {
    const untilLoaded = await freshPage();
    answer = null;
    for (let i = 0; i < 5; i++) void untilLoaded(gone);
    await pass(0);
    expect(asked).toHaveBeenCalledTimes(1);
  });

  it("reloads once when the browser remembers the failure, then gives up", async () => {
    let untilLoaded = await freshPage();
    void untilLoaded(gone);
    await pass(0);
    expect(reload).toHaveBeenCalledTimes(1);
    untilLoaded = await freshPage();
    const failed = vi.fn();
    void untilLoaded(gone).catch(failed);
    await pass(60_000);
    expect(failed).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ message: "Failed to fetch dynamically imported module" }));
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("isn't blamed for an error in the script itself", async () => {
    const untilLoaded = await freshPage();
    answer = null;
    const bug = new TypeError("undefined is not a function");
    const load = vi.fn(() => Promise.reject(bug));
    const failed = vi.fn();
    void untilLoaded(load).catch(failed);
    window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload: bug }));
    await pass(60_000);
    expect(failed).toHaveBeenCalledExactlyOnceWith(bug);
    expect(load).toHaveBeenCalledTimes(1);
    expect(asked).not.toHaveBeenCalled();
  });
});

describe("a script that is gone after a deploy", () => {
  beforeEach(() => {
    answer = page("/assets/index-two.js");
  });

  it("reloads the page, also for a script that isn't a screen", async () => {
    await freshPage();
    const payload = new Error("Unable to preload CSS for /assets/studio.css");
    const event = Object.assign(new Event("vite:preloadError", { cancelable: true }), { payload });
    window.dispatchEvent(event);
    await pass(0);
    expect(reload).toHaveBeenCalledTimes(1);
    expect(event.defaultPrevented).toBe(false);
  });

  it("reloads once per tab, then again only after a page that loaded everything", async () => {
    void (await freshPage())(gone);
    await pass(0);
    expect(reload).toHaveBeenCalledTimes(1);

    const failed = vi.fn();
    void (await freshPage())(gone).catch(failed);
    await pass(60_000);
    expect(failed).toHaveBeenCalledTimes(1);
    expect(reload).toHaveBeenCalledTimes(1);

    const untilLoaded = await freshPage();
    await pass(10_000);
    void untilLoaded(gone);
    await pass(0);
    expect(reload).toHaveBeenCalledTimes(2);
  });

  it("never reloads when storage is blocked", async () => {
    const untilLoaded = await freshPage();
    vi.stubGlobal("sessionStorage", {
      getItem: () => {
        throw new Error("blocked");
      },
    });
    const failed = vi.fn();
    void untilLoaded(gone).catch(failed);
    await pass(60_000);
    expect(failed).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
  });

  it("reloads once for a file that takes longer to fail than a page to settle", async () => {
    const slow = () => new Promise<never>((_, no) => setTimeout(() => void gone().catch(no), 12_000));
    for (let i = 0; i < 3; i++) {
      void (await freshPage())(slow).catch(() => undefined);
      await pass(60_000);
    }
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it("goes on saying that it needs a reload through the next outage", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    window.dispatchEvent(new Event("input"));
    answer = page(ENTRY);
    // The browser remembers this one, so only a reload gets it.
    void untilLoaded(gone);
    await pass(0);
    expect(getTrouble()).toBe("reload");
    answer = null;
    void untilLoaded(vi.fn(async () => "screen").mockRejectedValueOnce(new TypeError("Importing a module script failed.")));
    await pass(5_000);
    answer = page(ENTRY);
    await pass(60_000);
    expect(getTrouble()).toBe("reload");
  });

  it.each(["before", "after"])("leaves the reload to the person who typed something %s the file failed", async (when) => {
    const untilLoaded = await freshPage();
    const { getTrouble } = await import("./staleChunks.ts");
    answer = null;
    if (when === "before") window.dispatchEvent(new Event("input"));
    const settled = vi.fn();
    void untilLoaded(gone).then(settled, settled);
    await pass(5_000);
    expect(getTrouble()).toBe("away");
    if (when === "after") window.dispatchEvent(new Event("input"));
    answer = page("/assets/index-two.js");
    await pass(60_000);
    expect(getTrouble()).toBe("reload");
    expect(reload).not.toHaveBeenCalled();
    expect(settled).not.toHaveBeenCalled();
  });
});

describe("a part that loads by itself", () => {
  const once = () => vi.fn(async () => "part").mockRejectedValueOnce(new TypeError("Importing a module script failed."));

  /** Also tells the page of the failure, as Vite does before the import rejects. */
  const told = (error: Error) => async () => {
    window.dispatchEvent(Object.assign(new Event("vite:preloadError"), { payload: error }));
    throw error;
  };

  it("says nothing while the server is away, and comes when it is back", async () => {
    await freshPage();
    const { getTrouble, quietly } = await import("./staleChunks.ts");
    answer = null;
    const got = vi.fn();
    void quietly(once()).then(got);
    await pass(5_000);
    expect(getTrouble()).toBeNull();
    answer = page(ENTRY);
    await pass(15_000);
    expect(got).toHaveBeenCalledWith("part");
  });

  it("doesn't hide that something somebody opened waits", async () => {
    const untilLoaded = await freshPage();
    const { getTrouble, quietly } = await import("./staleChunks.ts");
    answer = null;
    void quietly(once());
    await pass(500);
    const got = vi.fn();
    void untilLoaded(once()).then(got);
    await pass(0);
    expect(getTrouble()).toBe("away");
    answer = page(ENTRY);
    await pass(15_000);
    expect(got).toHaveBeenCalledWith("part");
    expect(getTrouble()).toBeNull();
  });

  it.each([true, false])("neither reloads nor asks for it when a deploy took its file, before somebody asks (typed: %s)", async (typed) => {
    const untilLoaded = await freshPage();
    const { byItself, getTrouble } = await import("./staleChunks.ts");
    answer = page("/assets/index-two.js");
    if (typed) window.dispatchEvent(new Event("input"));
    const part = byItself();
    void untilLoaded(told(new TypeError("Failed to fetch dynamically imported module")), part).catch(() => undefined);
    await pass(5_000);
    expect(reload).not.toHaveBeenCalled();
    expect(getTrouble()).toBeNull();
    part.ask();
    await pass(0);
    expect(reload).toHaveBeenCalledTimes(typed ? 0 : 1);
    expect(getTrouble()).toBe(typed ? "reload" : null);
  });
});

it("Try again checks the connection without waiting for the next automatic check", async () => {
  const untilLoaded = await freshPage();
  answer = null;
  const load = vi.fn(gone);
  const got = vi.fn();
  void untilLoaded<string>(load).then(got);
  await pass(1000);
  answer = page(ENTRY);
  load.mockResolvedValue("screen" as never);
  const chunks = await import("./staleChunks.ts");
  chunks.retryChunks();
  await pass(0);
  expect(got).toHaveBeenCalledWith("screen");
});
