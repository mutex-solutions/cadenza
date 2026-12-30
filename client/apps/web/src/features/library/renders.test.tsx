// Count each row's render (one accessible label) as well as commits of the whole mounted screen.
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeAll, expect, it, onTestFinished, vi } from "vitest";
import * as state from "@cadenza/app-state";
import { libItem, libPage, makeServices, threadView } from "../../app/test/helpers.tsx";
import { renderCounts } from "../../app/test/renderCounts.tsx";
import { forgetKeys, loadKeys } from "../../app/keys.tsx";
import { groupByPref } from "../../app/prefs.ts";
import { loadLate } from "./lazy.tsx";
import { useAboveRows } from "./aboveRows.ts";
import { Sidebar } from "./Sidebar.tsx";
import { useRecent } from "./useRecent.ts";

beforeAll(async () => void (await loadLate()));
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
});

const libraryCall = "GET /api/v1/library";
const row = (id: string) => document.querySelector<HTMLElement>(`[data-row="${id}"]`)!;

async function mount(next?: string) {
  vi.useFakeTimers({ now: new Date(2026, 5, 15, 12) }); // a minute later is the same day
  const items = [libItem("a", { unread: true }), libItem("b"), libItem("c")];
  const made = makeServices({
    [libraryCall]: ({ url }) => (url.includes("cursor=") ? libPage([libItem("d")]) : libPage(items, {}, next)),
    "GET /api/v1/threads/other": () => ({ body: threadView("other") }),
  });
  const { library, recent, sync } = made.services;
  await library.reload();
  const label = vi.spyOn(state, "rowFacts");
  const measure = renderCounts(<Sidebar />, made);
  await act(async () => {});
  expect(label.mock.calls.map(([item]) => item.id)).toEqual(["a", "b", "c"]);
  const check = async (name: string, run: () => void | Promise<void>, rows: string[], commits: number, calls: string[] = []) => {
    label.mockClear();
    const counts = await measure(run);
    expect.soft({ ...counts, rows: label.mock.calls.map(([item]) => item.id) }, name).toEqual({ commits, calls, rows });
  };
  return { check, items, library, recent, sync };
}

it("redraws only the two changed tab stops, never the list for a scroll or menu", async () => {
  const { check } = await mount();
  await check("scroll", () => void fireEvent.scroll(document.querySelector(".side-list")!), [], 0);
  await check("first focus", () => row("a").focus(), [], 1);
  await check("next focus", () => row("b").focus(), ["a", "b"], 1);
  await check("open menu", () => void fireEvent.contextMenu(row("b")), [], 1);
  expect(screen.getByRole("menu")).toBeTruthy();
  await check("close menu", () => void fireEvent.keyDown(screen.getByRole("menu"), { key: "Escape" }), [], 1);
  expect(screen.queryByRole("menu")).toBeNull();
});

it("keeps unchanged rows through pagination, fresh server objects and time changes", async () => {
  const { check, items, library } = await mount("more");
  await check("next page", () => library.loadMore(), ["d"], 2, [libraryCall]);
  expect(row("d")).toBeTruthy();
  await check("read", () => library.markSeen("a"), ["a"], 1);
  expect(row("a").getAttribute("aria-label")).not.toMatch(/, new$/);
  items[0]!.unread = false;
  items[1]!.title = "Changed";
  await check("rename", () => library.reload(), ["b"], 2, [libraryCall, libraryCall]);
  expect(row("b").textContent).toContain("Changed");
  vi.setSystemTime(Date.now() + 60_000);
  await check("new minute", () => row("a").focus(), ["a", "b", "c", "d"], 1);
  expect(row("a").getAttribute("aria-label")).toContain("2 minutes ago");
});

async function mountBeyondPage() {
  vi.useFakeTimers();
  const other = libItem("other");
  const star = libItem("star", { starred: true });
  const need = libItem("need", { needs_you: true });
  const made = makeServices({
    [libraryCall]: ({ url }) => {
      if (url.includes("q=")) return libPage([other]);
      if (url.includes("star=true")) return libPage([star]);
      if (url.includes("need=true")) return libPage([need]);
      return libPage([other], { total: 3, matching: 3, starred: 1, needs_you: 1 }, "more");
    },
  });
  const { library } = made.services;
  await library.reload();
  const label = vi.spyOn(state, "rowFacts");
  const measure = renderCounts(<Sidebar currentId="star" />, made);
  await act(async () => {});
  expect(row("star").getAttribute("aria-current")).toBe("page");
  expect(row("need")).toBeTruthy();
  label.mockClear();
  return { library, label, measure, other, star, need };
}

it("redraws only changed rows, including Starred and Needs you below the page", async () => {
  const { library, label, measure, other, star, need } = await mountBeyondPage();
  other.title = "Changed";
  await measure(() => library.reload());
  expect(row("other").textContent).toContain("Changed");
  expect.soft(label.mock.calls.map(([item]) => item.id)).toEqual(["other"]);
  label.mockClear();
  star.access = { mode: "all", grants: 2 };
  need.title = "New question";
  await measure(() => library.reload());
  expect(label.mock.calls.map(([item]) => item.id)).toEqual(["need", "star"]);
  expect(row("need").textContent).toContain("New question");
  expect(library.getState().starred[0]?.access?.grants).toBe(2);
});

it("keeps Starred and Needs you until search answers without paging the old query", async () => {
  const { library, measure } = await mountBeyondPage();
  const star = row("star");
  const need = row("need");
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "o" } });
  expect.soft(row("star")).toBe(star);
  expect.soft(row("need")).toBe(need);
  expect((await measure(() => library.loadMore())).calls).toEqual([]);
  await act(() => vi.advanceTimersByTimeAsync(0));
  expect(row("other")).toBeTruthy();
  expect(row("star")).toBeNull();
  expect(row("need")).toBeNull();
});

it("drops only the previous content hit's link while typing", async () => {
  vi.useFakeTimers();
  const items = [libItem("body", { found: { in: "text", post: "p_1" } }), libItem("plan"), libItem("planner")];
  const made = makeServices({ [libraryCall]: () => libPage(items) });
  const { library } = made.services;
  library.setFilters((f) => ({ ...f, q: "plan" }));
  await library.reload();
  const label = vi.spyOn(state, "rowFacts");
  renderCounts(<Sidebar />, made);
  await act(async () => {});
  expect(label.mock.calls.map(([item]) => item.id)).toEqual(["body", "plan", "planner"]);
  expect(row("body").getAttribute("href")).toContain("p_1");
  label.mockClear();
  fireEvent.change(screen.getByRole("searchbox"), { target: { value: "plann" } });
  expect(row("body").getAttribute("href")).not.toContain("p_1");
  expect(label.mock.calls.map(([item]) => item.id)).toEqual(["body"]);
});

it("keeps other openings and sync traffic out of the rows", async () => {
  const { check, recent, sync } = await mount();
  await check("recent", () => recent.opened({ kind: "public", url: "https://example.com/p/test", title: "Test", where: "Here" }), [], 1);
  await check("other thread", async () => void (await sync.openThread("other")), [], 0, ["GET /api/v1/threads/other"]);
});

it("keeps the rows while typing and asks once after the last key", async () => {
  groupByPref.set("client");
  onTestFinished(() => groupByPref.set("date"));
  const { check } = await mount();
  const input = screen.getByRole("searchbox");
  const original = row("a");
  for (const value of ["a", "ar"]) await check(value, () => void fireEvent.change(input, { target: { value } }), [], 1);
  expect.soft(row("a").closest("section")?.querySelector(".sess-h")?.textContent).toContain("Codex");
  await check("results", async () => void (await vi.advanceTimersByTimeAsync(0)), ["a", "b", "c"], 1, [libraryCall]);
  expect(row("a").closest("section")?.querySelector(".sess-h")).toBeNull();
  expect(row("a") === original).toBe(true);
});

it("hides the pending requests for Recent in the same commit", async () => {
  const made = makeServices({ "GET /api/v1/shared": () => ({ body: { items: [] } }) });
  function Pending() {
    const { showing } = useRecent();
    const { fresh } = useAboveRows(!showing);
    return <span>{fresh ? "fresh" : "ask again"}</span>;
  }
  const measure = renderCounts(<Pending />, made);
  await act(async () => {});
  expect(screen.getByText("fresh")).toBeTruthy();
  expect(await measure(() => made.services.recent.show(true))).toEqual({ commits: 1, calls: [] });
  expect(screen.getByText("ask again")).toBeTruthy();
});

it("takes the globe off a row when its last open page ends, without a word from the server", async () => {
  vi.useFakeTimers();
  const items = [libItem("page", { public: true, public_until: Date.now() + 90_000 }), libItem("open", { public: true })];
  const made = makeServices({ [libraryCall]: () => libPage(items) });
  await made.services.library.reload();
  renderCounts(<Sidebar />, made);
  await act(async () => {});
  const globes = () => ["page", "open"].map((id) => row(id).querySelector(".see")?.textContent === "Public");
  expect(globes()).toEqual([true, true]);
  await act(() => vi.advanceTimersByTimeAsync(180_000));
  expect(globes()).toEqual([false, true]);
});

it("keeps the Tab stop on a row focused before the keys arrived", async () => {
  forgetKeys();
  onTestFinished(loadKeys);
  await mount();
  act(() => row("b").focus());
  await act(loadKeys);
  expect(row("b").tabIndex).toBe(0);
  expect(row("a").tabIndex).toBe(-1);
});
