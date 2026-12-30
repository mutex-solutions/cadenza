import { afterEach, beforeEach, expect, it, vi } from "vitest";

const gone = () => new TypeError("Importing a module script failed.");
/** The files that can't be had now, and those WebKit will never import again under the same address. */
let away: Set<string>;
let stuck: Set<string>;
const load = vi.fn(async (file: string) => {
  if (away.has(file)) throw gone();
  if (file === "Page.js" || file.startsWith("Page.js?")) {
    // Its part is asked for only when it is imported by itself.
    if (away.has("part.js")) stuck.add("part.js").add(file);
    if (stuck.has("part.js") || stuck.has(file)) throw gone();
  }
  stuck.delete(file);
  return `${file} loaded`;
});

let loadLater: typeof import("./loadAgain.ts").loadLater;
beforeEach(async () => {
  vi.resetModules();
  ({ loadLater } = await import("./loadAgain.ts"));
  away = new Set();
  stuck = new Set();
  document.head.innerHTML = '<link rel="modulepreload" href="/assets/part.js">';
});
afterEach(() => {
  document.head.innerHTML = "";
  load.mockClear();
});

it("loads a file once when nothing is wrong", async () => {
  expect(await loadLater("Page.js", load)).toBe("Page.js loaded");
  expect(load.mock.calls).toEqual([["Page.js"]]);
});

it("gets past a file that WebKit remembers as failed, once and after a second outage", async () => {
  for (const address of ["Page.js?again=1", "Page.js?again=3"]) {
    away.add("part.js");
    await expect(loadLater("Page.js", load)).rejects.toThrow("Importing");
    if (address.endsWith("3")) await expect(loadLater("Page.js", load)).rejects.toThrow("Importing");
    away.clear();
    expect(await loadLater("Page.js", load)).toBe(`${address} loaded`);
    stuck.add("Page.js");
  }
});

it("asks for a file that must run only once by the file that passes it on", async () => {
  away.add("part.js");
  await expect(loadLater("Page.js", load, "again-Page.js")).rejects.toThrow("Importing");
  away.clear();
  expect(await loadLater("Page.js", load, "again-Page.js")).toBe("again-Page.js?again=1 loaded");
});

it("asks for the files that Vite doesn't name too", async () => {
  document.head.innerHTML = "";
  away.add("part.js");
  await expect(loadLater("Page.js", load, undefined, ["part.js"])).rejects.toThrow("Importing");
  away.clear();
  expect(await loadLater("Page.js", load, undefined, ["part.js"])).toBe("Page.js?again=1 loaded");
});

it("leaves a file's own error alone", async () => {
  const own = vi.fn(async () => Promise.reject(new Error("x is not a function")));
  await expect(loadLater("Page.js", own)).rejects.toThrow("x is not a function");
  await expect(loadLater("Page.js", own)).rejects.toThrow("x is not a function");
  expect(own).toHaveBeenCalledTimes(2);
});

it("asks for a file that never came under another address, and for one just asked for under its own", async () => {
  vi.useFakeTimers();
  try {
    const waits = vi.fn((file: string) => (file.includes("?") ? Promise.resolve(file) : new Promise(() => {})));
    const { untilLoaded } = await import("./staleChunks.ts");
    const html = '<script type="module" src="/assets/index.js"></script><script src="/config.js"></script>';
    const built = new DOMParser().parseFromString(html, "text/html");
    vi.spyOn(document, "querySelector").mockImplementation((q: string) => built.querySelector(q));
    vi.stubGlobal("fetch", async () => new Response(html));
    const got = vi.fn();
    const screen = () => untilLoaded(() => loadLater("Page.js", waits));
    void Promise.all([screen(), screen()]).then(got);
    await vi.advanceTimersByTimeAsync(59_000);
    void loadLater("New.js", waits);
    await vi.advanceTimersByTimeAsync(1_000);
    void loadLater("New.js", waits);
    // A dependency can hang too. It must not hold up the retry forever.
    await vi.advanceTimersByTimeAsync(3_000);
    expect(got).toHaveBeenCalledExactlyOnceWith(["Page.js?again=1", "Page.js?again=1"]);
    expect(waits.mock.calls.map(([f]) => f)).toEqual(["Page.js", "New.js", "part.js", "Page.js?again=1"]);
    // Whoever asks later gets the same one, so it runs once.
    const later = loadLater("Page.js", waits);
    await vi.advanceTimersByTimeAsync(3_000);
    expect(await later).toBe("Page.js?again=1");
  } finally {
    vi.restoreAllMocks();
    vi.unstubAllGlobals();
    vi.useRealTimers();
  }
});

it("shares a late original with a new screen that joined during the retry", async () => {
  const { passOver } = await import("./loadAgain.ts");
  vi.useFakeTimers();
  try {
    let arrive!: (value: string) => void;
    const stalled = vi.fn(
      (file: string) =>
        new Promise<string>((resolve) => {
          if (file === "Page.js") arrive = resolve;
        }),
    );
    void loadLater("Page.js", stalled);
    await vi.advanceTimersByTimeAsync(3000);
    passOver();
    const got = vi.fn();
    void loadLater("Page.js", stalled).then(got);
    await vi.advanceTimersByTimeAsync(72_000);
    arrive("original");
    await vi.advanceTimersByTimeAsync(0);
    expect(got).toHaveBeenCalledExactlyOnceWith("original");
    expect(await loadLater("Page.js", stalled)).toBe("original");
    expect(stalled).toHaveBeenCalledTimes(3);
  } finally {
    vi.useRealTimers();
  }
});

it("asks for no other address on a page for keys, which has no hash for it", async () => {
  history.replaceState(null, "", "/settings/agent-keys");
  document.head.insertAdjacentHTML("beforeend", '<meta name="cadenza-page" content="keys">');
  away.add("part.js");
  await expect(loadLater("Page.js", load)).rejects.toThrow("Importing");
  away.clear();
  await expect(loadLater("Page.js", load)).rejects.toThrow("Importing");
  expect(load.mock.calls.map(([file]) => file)).toEqual(["Page.js", "Page.js"]);
});
