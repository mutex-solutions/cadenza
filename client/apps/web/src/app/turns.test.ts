import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { afterFirstScreen, firstScreenShows, forgetFirstScreen, loadAhead, loadBehind } from "./firstScreen.ts";
import { lazy } from "./lazy.ts";
import { byItself, untilLoaded } from "./staleChunks.ts";

beforeEach(() => {
  forgetFirstScreen();
  vi.useFakeTimers();
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.useRealTimers();
});

const never = new Promise<void>(() => {});

/** A file that comes when told to; `asked` holds the names in the order they were asked for. */
function files() {
  const asked: string[] = [];
  const come: Record<string, () => void> = {};
  const file = (name: string) => () => {
    asked.push(name);
    return new Promise<void>((r) => (come[name] = r));
  };
  return { asked, come, file };
}

/** The rows show, and a frame later `next` runs. */
async function shows(next?: () => void) {
  firstScreenShows(next);
  await vi.advanceTimersByTimeAsync(200);
}

it("what loads by itself waits for the next screen's files", async () => {
  const { asked, come, file } = files();
  await shows(() => void loadAhead(file("page")));
  void loadBehind(file("menu"), never);
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["page"]);
  come.page!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["page", "menu"]);
});

it("a screen opened meanwhile goes before the parts that still wait", async () => {
  const { asked, come, file } = files();
  await shows();
  for (const name of ["a", "b", "c", "d", "e"]) void loadBehind(file(name), never);
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c"]);
  void loadAhead(file("page"));
  come.a!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c", "page"]);
  come.page!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c", "page", "d"]);
});

it("at most three parts start when several finish together", async () => {
  const { asked, come, file } = files();
  await shows();
  for (const name of "abcdefgh") void loadBehind(file(name), never);
  expect(asked).toEqual(["a", "b", "c"]);
  come.a!();
  come.b!();
  come.c!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c", "d", "e", "f"]);
  come.d!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked.at(-1)).toBe("g");
});

it("a screen that is opened holds back the parts that haven't started", async () => {
  const { asked, come, file } = files();
  await shows();
  const Screen = lazy(() => file("screen")().then(() => ({ default: () => null })));
  const leave = Screen.preload();
  void untilLoaded(file("usage"), byItself());
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["screen"]);
  come.screen!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["screen", "usage"]);
  leave();
});

it("a part somebody asks for doesn't wait for its turn", async () => {
  const { asked, file } = files();
  await shows(() => void loadAhead(file("page")));
  let ask = () => {};
  void loadBehind(file("menu"), new Promise<void>((r) => (ask = r)));
  ask();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["page", "menu"]);
});

it.each([
  ["fails", () => Promise.reject(new Error("gone")), 0],
  ["hangs", () => new Promise(() => {}), 10_000],
])("the parts come all the same when the next screen's file %s", async (_, load, ms) => {
  const { asked, file } = files();
  await shows(() => void loadAhead(load).catch(() => undefined));
  void loadBehind(file("menu"), never);
  await vi.advanceTimersByTimeAsync(ms);
  expect(asked).toEqual(["menu"]);
});

it("before the first screen nothing waits: it needs those parts", async () => {
  const { asked, file } = files();
  void loadAhead(file("page"));
  void loadBehind(file("keys"), never);
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["page", "keys"]);
});

it("a part that has nothing to wait for is handed on as it is", () => {
  const loads = Promise.resolve("keys");
  expect(loadBehind(() => loads, never)).toBe(loads);
});

it("a part whose button shows already doesn't wait for the next screen's files", async () => {
  const { asked, file } = files();
  await shows(() => void loadAhead(file("page")));
  void untilLoaded(file("filter"), byItself(false, true));
  void untilLoaded(file("usage"), byItself());
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["page", "filter"]);
});

it("rows that come after the longest wait get the next screen's files all the same, once and before the parts that wait", async () => {
  const { asked, come, file } = files();
  afterFirstScreen(() => {});
  await vi.advanceTimersByTimeAsync(4000);
  for (const name of ["a", "b", "c", "d"]) void loadBehind(file(name), never);
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c"]);
  firstScreenShows(() => void loadAhead(file("page")));
  firstScreenShows(() => void loadAhead(file("page again")));
  come.a!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c", "page"]);
  come.page!();
  await vi.advanceTimersByTimeAsync(0);
  expect(asked).toEqual(["a", "b", "c", "page", "d"]);
});

it("the longest wait that ends as the rows show asks for the next screen's files once", async () => {
  // As in a hidden tab, which draws no frames.
  vi.stubGlobal("requestAnimationFrame", () => 0);
  const { asked, file } = files();
  afterFirstScreen(() => {});
  await vi.advanceTimersByTimeAsync(3900);
  const page = () => void loadAhead(file("page"));
  firstScreenShows(page);
  await vi.advanceTimersByTimeAsync(100);
  expect(asked).toEqual(["page"]);
  firstScreenShows(page);
  await vi.advanceTimersByTimeAsync(1000);
  expect(asked).toEqual(["page"]);
});

it("a later screen asks for nothing more once the first one showed", async () => {
  const { asked, file } = files();
  await shows();
  firstScreenShows(() => void loadAhead(file("page")));
  await vi.advanceTimersByTimeAsync(5000);
  expect(asked).toEqual([]);
});
