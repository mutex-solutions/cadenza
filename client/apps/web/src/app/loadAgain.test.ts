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
