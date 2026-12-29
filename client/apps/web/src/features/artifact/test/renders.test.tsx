// The open artifact should not hear the entire inbox, or redraw because a different row changed.
import { act, fireEvent, screen, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { firstScreenShows } from "../../../app/firstScreen.ts";
import { KeyProvider } from "../../../app/keys.tsx";
import { Shell } from "../../../app/shell/Shell.tsx";
import { libItem, libPage, makeServices, threadView } from "../../../app/test/helpers.tsx";
import { renderCounts } from "../../../app/test/renderCounts.tsx";
import { settle } from "../../sharing/useSettled.ts";
import * as menus from "../menuItems.ts";
import { access, machines } from "./setup.tsx";
import "../../../app/test/screens.ts";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));
const settleMs = settle.ms;
afterEach(() => {
  vi.restoreAllMocks();
  vi.useRealTimers();
  settle.ms = settleMs;
  document.cookie = "cadenza_csrf=; Max-Age=0";
});

async function mountReader(starBelowPage = false) {
  // As a signed-in browser has it: without one, a change asks the server for its value first.
  document.cookie = "cadenza_csrf=ana-1";
  history.replaceState(null, "", "/a/t1");
  // Share redraws once the page has stood still for this long, which on a busy machine is in the middle of a count.
  settle.ms = 60_000;
  const items = [libItem("t1", { starred: starBelowPage }), libItem("t2")];
  const made = makeServices({
    "GET /api/v1/library": ({ url }) => {
      if (!starBelowPage) return libPage(items);
      return url.includes("star=true") ? libPage([items[0]!]) : libPage([items[1]!], { total: 2, matching: 2, starred: 1 }, "more");
    },
    "GET /api/v1/threads/t1": () => ({ body: threadView("t1") }),
    "GET /api/v1/threads/t2": () => ({ body: threadView("t2") }),
    "POST /api/v1/artifacts/t1/unsent": () => ({}),
    "POST /api/v1/threads/t1/read": () => ({}),
    "GET /api/v1/artifacts/t1/access": () => ({ body: access() }),
    "GET /api/v1/access": () => ({ body: { level: 2 } }),
    "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
    "GET /api/v1/machines": () => ({ body: machines }),
    "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  });
  const { library, sync } = made.services;
  await library.reload();
  vi.useFakeTimers();
  firstScreenShows();
  await vi.runAllTimersAsync();
  vi.useRealTimers();
  const reader = vi.spyOn(menus, "artifactMenu");
  const measure = renderCounts(
    <KeyProvider>
      <Shell />
    </KeyProvider>,
    made,
  );
  await screen.findByRole("heading", { level: 1, name: "Thread t1" });
  await act(() => vi.dynamicImportSettled());
  expect(reader).toHaveBeenCalled();
  reader.mockClear();
  return { items, reader, measure, library, sync };
}

it("leaves an open star below the first page alone when another title changes", async () => {
  const { items, reader, measure, library } = await mountReader(true);
  items[1]!.title = "Another title";
  const reload = await measure(() => library.reload());
  expect(reload.calls).toEqual(["GET /api/v1/library", "GET /api/v1/library"]);
  expect(screen.getByText("Another title")).toBeTruthy();
  expect(reader).not.toHaveBeenCalled();
});

it("leaves the reader alone while its sidebar and other threads update", async () => {
  const { items, reader, measure, library, sync } = await mountReader();
  const other = await measure(async () => void (await sync.openThread("t2")));
  expect.soft(other).toEqual({ commits: 0, calls: ["GET /api/v1/threads/t2"] });
  expect.soft(reader, "sync").not.toHaveBeenCalled();
  reader.mockClear();
  items[1]!.title = "New title";
  const reload = await measure(() => library.reload());
  expect.soft(reload).toEqual({ commits: 2, calls: ["GET /api/v1/library"] });
  expect(screen.getByText("New title")).toBeTruthy();
  expect.soft(reader, "sidebar").not.toHaveBeenCalled();
  items[0]!.starred = true;
  await act(() => library.reload());
  expect(reader).toHaveBeenLastCalledWith(expect.objectContaining({ starred: true }), expect.anything());
  const main = within(screen.getByRole("main"));
  const more = main.getByRole("button", { name: "More" });
  expect(await measure(() => void fireEvent.click(more))).toEqual({ commits: 1, calls: [] });
  fireEvent.click(screen.getByRole("menuitem", { name: /^Comment/ }));
  const input = within(await screen.findByRole("dialog", { name: "Comment" })).getByRole("textbox");
  await act(() => vi.dynamicImportSettled());
  reader.mockClear();
  for (const value of ["a", "ab"]) {
    const calls = value === "a" ? ["POST /api/v1/artifacts/t1/unsent"] : [];
    expect.soft(await measure(() => void fireEvent.change(input, { target: { value } }))).toEqual({ commits: 1, calls });
    expect.soft(reader, "typing").not.toHaveBeenCalled();
  }
});
