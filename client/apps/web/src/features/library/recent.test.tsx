import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { RECENT_KEY, parseRecent, serializeRecent, type RecentEntry } from "@cadenza/app-state";
import { ToastView } from "@cadenza/ui-web";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import { browserRecent } from "../../app/recent.ts";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";
import { Sidebar } from "./Sidebar.tsx";

const shared = libItem("sh1", {
  title: "Pricing notes",
  author: "shared",
  shared_url: "https://c.example.com/s/abcdefgh",
  updated_at: 5_000,
  groups: { client: "shared", author: "shared" },
});
const updatedAt = Date.now() - 60_000;
const routes = {
  "GET /api/v1/library": () =>
    libPage([
      libItem("t1", { title: "Checkout redesign", unread: true, updated_at: updatedAt }),
      libItem("t2", { title: "Old notes" }),
      shared,
    ]),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
  "POST /api/v1/threads/t1/read": () => ({ status: 503, body: { error: { kind: "unavailable", message: "Unavailable" } } }),
};
const entry = (url: string, extra: Partial<RecentEntry> = {}): RecentEntry => ({
  url,
  kind: "public",
  title: "Release notes",
  where: "cadenza.mutex.solutions",
  openedAt: Date.now() - 3 * 3600_000,
  ...extra,
});
const saved = (...list: RecentEntry[]) => localStorage.setItem(RECENT_KEY, serializeRecent(list));
const t1 = entry(`${location.origin}/a/t1`, { kind: "artifact", title: "Checkout redesign", where: "Home", source: "", id: "t1" });
const pub = entry("https://cadenza.mutex.solutions/p/rel");

function page() {
  const made = makeServices(routes);
  renderWith(
    <>
      <LibraryPage />
      <ToastView toaster={made.services.toaster} />
    </>,
    made.services,
  );
  return made;
}

// A test here presses the menus at once.
beforeAll(async () => void (await loadLate()));
beforeEach(() => history.replaceState(null, "", "/"));

it("forgets only the missing artifact on this source", async () => {
  const other = { ...t1, source: "other", url: "https://other.example.com/a/t1" };
  saved(t1, other);
  const { services } = makeServices({
    "GET /api/v1/threads/t1": () => ({ status: 404, body: { error: { kind: "not_found", message: "Gone" } } }),
  });
  await expect(services.sync.openThread("t1")).rejects.toThrow("Gone");
  expect(parseRecent(localStorage.getItem(RECENT_KEY))).toEqual([other]);
});

describe("new marks", () => {
  it("announces new activity for dotted rows without opening history", async () => {
    page();
    const checkout = await screen.findByRole("link", { name: /^Checkout redesign/ });
    const old = screen.getByRole("link", { name: /^Old notes/ });
    const copy = screen.getByRole("link", { name: /^Pricing notes/ });
    expect(checkout.getAttribute("aria-label")).toMatch(/, new activity$/);
    expect(copy.getAttribute("aria-label")).toMatch(/, new activity$/);
    expect(old.getAttribute("aria-label")).not.toMatch(/new activity|changed since/);
    expect(checkout.querySelector(".new-dot")?.getAttribute("title")).toBe("new activity");
    expect(old.querySelector(".new-dot")).toBeNull();
    expect(copy.querySelector(".new-dot")).toBeTruthy();
  });
  it("announces changes after opening an artifact or a copy in this browser", async () => {
    saved(t1, entry("https://c.example.com/s/abcdefgh", { kind: "shared", openedAt: 1_000 }));
    page();
    const checkout = await screen.findByRole("link", { name: /^Checkout redesign/ });
    const copy = screen.getByRole("link", { name: /^Pricing notes/ });
    expect(checkout.getAttribute("aria-label")).toMatch(/, changed since you opened it$/);
    expect(copy.getAttribute("aria-label")).toMatch(/, changed since you opened it$/);
  });
  it("keeps a shared copy you open from its row, so its mark goes", async () => {
    const { services } = page();
    const row = await screen.findByRole("link", { name: /^Pricing notes/ });
    row.addEventListener("click", (e) => e.preventDefault());
    fireEvent.click(row);
    expect(services.recent.getState().entries[0]).toMatchObject({
      url: "https://c.example.com/s/abcdefgh",
      kind: "shared",
      title: "Pricing notes",
    });
    await waitFor(() => expect(screen.getByRole("link", { name: /^Pricing notes/ }).querySelector(".new-dot")).toBeNull());
  });
});

describe("Recently viewed", () => {
  it("has no chip until something was opened", async () => {
    page();
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    expect(screen.queryByRole("button", { name: /^Recently viewed/ })).toBeNull();
  });

  it("does not say an artifact changed after opening when marking it read failed", async () => {
    saved({ ...t1, openedAt: updatedAt + 1 });
    const { services } = page();
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    await act(async () => {
      services.library.markSeen("t1");
      await services.sync.markRead("t1");
      await services.library.reload();
      services.recent.show(true);
    });
    const row = within(await screen.findByRole("region", { name: "Recently viewed" })).getByRole("link", { name: /^Checkout redesign/ });
    expect(row.getAttribute("aria-label")).toMatch(/, new activity$/);
    expect(row.querySelector(".new-dot")?.getAttribute("title")).toBe("new activity");
  });

  it("shows what you opened, newest first, in place of the library, with new marks", async () => {
    saved(pub, { ...t1, openedAt: Date.now() - 60 * 60_000 });
    page();
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: "Recently viewed, 2" }));
    const list = await screen.findByRole("region", { name: "Recently viewed" });
    const rows = within(list).getAllByRole("link");
    expect(rows.map((r) => r.getAttribute("aria-label"))).toEqual([
      "Checkout redesign, Artifact · Home, opened 1h ago, changed since you opened it",
      "Release notes, Public page · cadenza.mutex.solutions, opened 3h ago",
    ]);
    expect(rows[0]?.getAttribute("href")).toBe("/a/t1");
    expect(rows[1]?.getAttribute("href")).toBe(pub.url);
    expect(screen.queryByRole("link", { name: /^Old notes/ })).toBeNull();
    fireEvent.click(rows[0]!);
    expect(location.pathname).toBe("/a/t1");
  });

  it("searches what you opened, and hides it again", async () => {
    saved(pub, t1);
    const { services } = page();
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    act(() => services.recent.show(true));
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "release" } });
    const list = await screen.findByRole("region", { name: "Recently viewed" });
    await waitFor(() => expect(within(list).getAllByRole("link")).toHaveLength(1));
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "zzz" } });
    expect(await within(list).findByText("Nothing you opened matches “zzz”.")).toBeTruthy();
    act(() => services.recent.show(false));
    expect(screen.queryByRole("region", { name: "Recently viewed" })).toBeNull();
  });

  it("removes one or all, each with Undo, and saves it", async () => {
    saved(pub, t1);
    page();
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: /^Recently viewed/ }));
    fireEvent.click(await screen.findByRole("button", { name: "Remove Release notes from Recently viewed" }));
    await waitFor(() => expect(parseRecent(localStorage.getItem(RECENT_KEY)).map((e) => e.url)).toEqual([t1.url]));
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(screen.getAllByRole("button", { name: /from Recently viewed$/ })).toHaveLength(2);
    fireEvent.click(screen.getByRole("button", { name: "Clear all" }));
    expect(screen.getByText("Nothing opened yet.")).toBeTruthy();
    await waitFor(() => expect(localStorage.getItem(RECENT_KEY)).toBe("[]"));
  });

  it("shows in the sidebar too, compact", async () => {
    saved(pub);
    const { services } = makeServices(routes);
    renderWith(<Sidebar />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: "Recently viewed, 1" }));
    expect((await screen.findByRole("region", { name: "Recently viewed" })).className).toContain("compact");
    expect(screen.queryByText("Public page · cadenza.mutex.solutions")).toBeNull();
  });

  it("reloads when another tab or a public page saves the list", async () => {
    const store = browserRecent();
    await vi.waitFor(() => expect(store.getState().entries).toEqual([]));
    saved(pub);
    window.dispatchEvent(new StorageEvent("storage", { key: RECENT_KEY }));
    await vi.waitFor(() => expect(store.getState().entries).toEqual([pub]));
  });
});
