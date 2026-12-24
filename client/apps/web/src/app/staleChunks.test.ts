import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const ENTRY = "/assets/index-one.js";
const page = (entry: string) => `<script type="module" src="${entry}"></script><div id="root"></div>`;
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

  it("waits on while a proxy answers in the server's place", async () => {
    const untilLoaded = await freshPage();
    asked
      .mockResolvedValueOnce(new Response("Bad gateway", { status: 502 }))
      .mockResolvedValueOnce(new Response("<h1>Sign in to the Wi-Fi</h1>"));
    const load = vi.fn(gone);
    void untilLoaded(load);
    await pass(500);
    expect(load).toHaveBeenCalledTimes(1);
    expect(reload).not.toHaveBeenCalled();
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
    expect(failed).toHaveBeenCalledTimes(1);
    expect(reload).toHaveBeenCalledTimes(1);
  });
});

describe("a script that is gone after a deploy", () => {
  beforeEach(() => {
    answer = page("/assets/index-two.js");
  });

  it("reloads the page, also for a script that isn't a screen", async () => {
    await freshPage();
    const event = new Event("vite:preloadError", { cancelable: true });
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

  it("leaves the reload to the person who typed something while the server was down", async () => {
    const untilLoaded = await freshPage();
    answer = null;
    const settled = vi.fn();
    void untilLoaded(gone).then(settled, settled);
    await pass(5_000);
    window.dispatchEvent(new Event("input"));
    answer = page("/assets/index-two.js");
    await pass(60_000);
    expect(reload).not.toHaveBeenCalled();
    expect(settled).not.toHaveBeenCalled();
  });
});
