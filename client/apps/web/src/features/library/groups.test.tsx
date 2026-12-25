// Five rows per session, old sessions under one line, what waits inside, and rows that stay as Done.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";
import { Sidebar } from "./Sidebar.tsx";
import { foldedPref } from "../../app/prefs.ts";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";

const NOW = Date.now();
const DAY = 24 * 3600_000;
const session = (n: number, prefix: string, extra: Partial<LibraryItem> = {}) =>
  Array.from({ length: n }, (_, i) => libItem(`${prefix}${i + 1}`, { updated_at: NOW - i, session_id: `s_${prefix}`, ...extra }));
const rows = () => screen.queryAllByRole("link", { name: /^Artifact/ }).map((l) => l.dataset.row);
const press = (name: string | RegExp) => fireEvent.click(screen.getByRole("button", { name }));

function setup(items: LibraryItem[]) {
  const server = { items };
  const { services, f } = makeServices({
    "GET /api/v1/library": (c) => {
      const need = new URL(c.url, "http://x").searchParams.get("need") === "true";
      return libPage(server.items.filter((i) => !need || i.needs_you));
    },
    // Asked under Needs you, about a row that no longer does.
    "GET /api/v1/threads/a1": () => ({ body: { thread: server.items[0] } }),
    "GET /api/v1/threads/a2": () => ({ body: { thread: server.items[1] } }),
    "POST /api/v1/threads/a2/status": () => ({ body: {} }),
  });
  return { server, services, f, reload: () => act(() => services.library.reload()) };
}

// A test here presses the menus at once.
beforeAll(async () => void (await loadLate()));
beforeEach(() => {
  history.replaceState(null, "", "/");
  localStorage.clear();
  // The groups folded by hand stay in memory too.
  foldedPref.set("");
});

describe("a session's rows", () => {
  it("shows five, five more in place with focus on the first new one, and five again", async () => {
    const t = setup(session(12, "a"));
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    expect(rows()).toHaveLength(5);
    press("Show 5 more in Codex shop-web");
    expect(rows()).toHaveLength(10);
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("a6"));
    press("Show 2 more in Codex shop-web");
    expect(rows()).toHaveLength(12);
    press("Show fewer in Codex shop-web");
    expect(rows()).toHaveLength(5);
    await waitFor(() => expect(document.activeElement?.textContent).toBe("Show 5 more"));
  });

  it("shows every row while a filter is on, with headings that don't fold", async () => {
    const t = setup(session(8, "a", { needs_you: true }));
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    press(/^vm0/);
    expect(rows()).toEqual([]);
    press(/^Needs you/);
    await waitFor(() => expect(rows()).toHaveLength(8));
    expect(screen.queryByRole("button", { name: /^vm0/ })).toBeNull();
    expect(screen.getByRole("heading", { name: /^vm0/ })).toBeTruthy();
  });

  it("opens far enough for the artifact beside the sidebar", async () => {
    const t = setup([...session(8, "a"), ...session(1, "o", { updated_at: NOW - 5 * DAY })]);
    const view = renderWith(<Sidebar currentId="a7" />, t.services);
    await waitFor(() => expect(rows()).toContain("a7"));
    view.unmount();
    renderWith(<Sidebar currentId="o1" />, t.services);
    await waitFor(() => expect(rows()).toContain("o1"));
    press(/^Older sessions/);
    expect(rows()).not.toContain("o1");
  });
});

describe("what waits inside", () => {
  it("is on the headings of a CLI and a session, folded or open", async () => {
    const t = setup([...session(2, "a", { unread: true }), ...session(1, "b", { needs_you: true })]);
    renderWith(<LibraryPage />, t.services);
    const head = await screen.findByRole("heading", { name: /^vm0/ });
    expect(head.textContent).toMatch(/2 sessions2 unread · 1 needs you$/);
    expect(screen.getByText("2 artifacts · 2 unread")).toBeTruthy();
    press(/^vm0/);
    expect(screen.getByRole("heading", { name: /^vm0/ }).textContent).toMatch(/1 needs you$/);
  });

  it("puts old sessions under one line; each opens in place", async () => {
    const old = [1, 2].map((n) => libItem(`o${n}`, { session_id: `s_o${n}`, updated_at: NOW - 4 * DAY - n, unread: n === 1 }));
    const t = setup([...session(1, "a"), ...old]);
    renderWith(<LibraryPage />, t.services);
    const line = await screen.findByRole("button", { name: /^Older sessions · 2/ });
    expect(line.textContent).toBe("Older sessions · 21 unread");
    expect(line.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(line);
    expect(rows()).toEqual(["a1"]);
    const heads = within(line.closest(".older") as HTMLElement).getAllByRole("button", { name: /Codex/ });
    expect(heads).toHaveLength(2);
    fireEvent.click(heads[1]!);
    expect(rows()).toEqual(["a1", "o2"]);
  });

  it("still shows the line when every session is old", async () => {
    const t = setup([libItem("o1", { updated_at: NOW - 4 * DAY })]);
    renderWith(<LibraryPage />, t.services);
    expect(await screen.findByRole("button", { name: /^Older sessions · 1/ })).toBeTruthy();
  });
});

describe("under Needs you", () => {
  it("keeps answered rows as Done, says when nothing needs you, and drops what you archive", async () => {
    const t = setup(session(2, "a", { needs_you: true, open_questions: 1 }));
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    press(/^Needs you/);
    await waitFor(() => expect(t.services.library.getState().loading).toBe(false));
    t.server.items = t.server.items.map((i) => ({ ...i, needs_you: false, open_questions: 0 }));
    await t.reload();
    expect(rows()).toEqual(["a1", "a2"]);
    expect(screen.getByRole("link", { name: /^Artifact a1,.*Done$/ })).toBeTruthy();
    expect(screen.getByText("Nothing needs you.")).toBeTruthy();
    press("More for Artifact a2");
    fireEvent.click(await screen.findByRole("menuitem", { name: /Archive/ }));
    await waitFor(() => expect(rows()).toEqual(["a1"]));
  });
});
