import { afterEach, beforeEach, expect, it, vi } from "vitest";

let backCloses: typeof import("./back.ts").backCloses;
let steps: unknown[];
let listening: EventListener | undefined;
/** A page that was just loaded: nothing is open, and only its own script listens. */
async function load() {
  if (listening) window.removeEventListener("popstate", listening);
  vi.resetModules();
  const listen = vi.spyOn(window, "addEventListener");
  ({ backCloses } = await import("./back.ts"));
  listening = listen.mock.calls.find(([name]) => name === "popstate")?.[1] as EventListener;
  listen.mockRestore();
}
/** The browser's Back: the entry before comes back, then the page hears of it. */
const goBack = () => {
  steps.pop();
  history.replaceState(steps[steps.length - 1], "");
  window.dispatchEvent(new PopStateEvent("popstate"));
};
const settled = () => new Promise((r) => setTimeout(r));

beforeEach(async () => {
  history.replaceState({ depth: 2 }, "", "/a/1?post=p");
  steps = [history.state];
  vi.spyOn(history, "pushState").mockImplementation((state, _, url) => {
    steps.push(state);
    history.replaceState(state, "", url);
  });
  vi.spyOn(history, "back").mockImplementation(() => queueMicrotask(goBack));
  await load();
});
afterEach(() => void vi.restoreAllMocks());

it("Back closes it and leaves the page where it was", async () => {
  const close = vi.fn();
  const done = backCloses(close);
  expect(history.state).toMatchObject({ depth: 2 });
  expect(steps).toHaveLength(2);
  goBack();
  expect(close).toHaveBeenCalledTimes(1);
  await done();
  expect(history.back).not.toHaveBeenCalled();
  expect([history.state, location.search]).toEqual([{ depth: 2 }, "?post=p"]);
  steps.push({ depth: 2 });
  goBack();
  expect(close).toHaveBeenCalledTimes(1);
});

it("closed another way it takes its step away, and says when that is done", async () => {
  const close = vi.fn();
  await backCloses(close)();
  expect(history.state).toEqual({ depth: 2 });
  expect(close).not.toHaveBeenCalled();
});

it("leaves the step of a screen that opened meanwhile", async () => {
  const done = backCloses(vi.fn());
  history.replaceState({ depth: 3 }, "", "/a/2");
  await done();
  expect(history.back).not.toHaveBeenCalled();
});

it("closes what is on top first, whichever way that goes", async () => {
  const [picture, words] = [vi.fn(), vi.fn()];
  const donePicture = backCloses(picture);
  backCloses(words);
  goBack();
  expect([words, picture].map((f) => f.mock.calls.length)).toEqual([1, 0]);
  // Closed by a button: its step goes, and the picture under it stays.
  await backCloses(words)();
  expect([words, picture].map((f) => f.mock.calls.length)).toEqual([1, 0]);
  await donePicture();
  expect(history.state).toEqual({ depth: 2 });
});

it("takes both steps away when both close at once", async () => {
  const [picture, words] = [backCloses(vi.fn()), backCloses(vi.fn())];
  await Promise.all([words(), picture()]);
  expect(steps).toEqual([{ depth: 2 }]);
});

it("Forward brings nothing back and leaves no step that does nothing", async () => {
  const close = vi.fn();
  await backCloses(close)();
  // Forward, to the step the picture had.
  steps.push({ depth: 2, czOver: 1 });
  history.replaceState(steps[1], "");
  window.dispatchEvent(new PopStateEvent("popstate"));
  await settled();
  expect(steps).toEqual([{ depth: 2 }]);
  expect(close).not.toHaveBeenCalled();
});

it("a page loaded again on such a step goes back to its own", async () => {
  const under = { depth: 2, czOver: 1 };
  history.pushState(under, "");
  history.pushState({ depth: 2, czOver: 2 }, "");
  await load();
  await settled();
  expect(steps).toEqual([{ depth: 2 }]);
  await load();
  await settled();
  expect(steps).toEqual([{ depth: 2 }]);
});
