// Five rows per session, old sessions under one line, what waits inside, and rows that stay as Done.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";
import { Sidebar } from "./Sidebar.tsx";
import { foldedPref, groupByPref } from "../../app/prefs.ts";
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
  // Sessions and old sessions are what grouping by client shows.
  groupByPref.set("client");
});

describe("more needs you than the list by date holds", () => {
  it("ends with a line that turns the filter on, which shows all of them", async () => {
    groupByPref.set("date");
    const all = Array.from({ length: 210 }, (_, i) => libItem(`n${i + 1}`, { needs_you: true, updated_at: NOW - i }));
    const { services } = makeServices({
      "GET /api/v1/library": (c) => {
        const q = new URL(c.url, "http://x").searchParams;
        const from = Number(q.get("cursor") ?? 0);
        const to = from + Number(q.get("limit") ?? 50);
        return libPage(all.slice(from, to), { total: 210, matching: 210, needs_you: 210 }, to < all.length ? String(to) : undefined);
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Artifact n1,/ });
    expect(screen.queryByRole("button", { name: /^Show all/ })).toBeNull();
    await act(() => services.library.openBox("d:need", 200));
    expect(rows()).toHaveLength(200);
    press("Show all 210 in Needs you");
    expect(services.library.getState().filters.need).toBe(true);
    // The line is gone with the headings: the keyboard goes on from the filter, above the first row.
    const chip = screen.getByRole("button", { name: "Needs you, 210" });
    expect(chip.getAttribute("aria-pressed")).toBe("true");
    expect(document.activeElement).toBe(chip);
    await waitFor(() => expect(screen.queryByRole("heading", { name: "Needs you" })).toBeNull());
    while (services.library.getState().next) await act(() => services.library.loadMore());
    expect(rows()).toHaveLength(210);
  }, 20_000);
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

  it.each(["client", "author"] as const)("keeps starred matches in their %s group while a filter is on", async (by) => {
    groupByPref.set(by);
    const items = [
      ...session(3, "a", { needs_you: true }),
      libItem("sh1", { needs_you: true, author: "person", groups: { client: "shared", author: "shared" } }),
    ];
    items[1] = { ...items[1]!, starred: true };
    const t = setup(items);
    renderWith(<LibraryPage />, t.services);
    expect(await screen.findByRole("region", { name: "Starred" })).toBeTruthy();
    expect(rows()).toEqual(["a2", "a1", "a3", "sh1"]);
    press(/^Needs you/);
    await waitFor(() => expect(rows()).toEqual(["a1", "a2", "a3", "sh1"]));
    expect(screen.queryByRole("region", { name: "Starred" })).toBeNull();
    const group = screen.getByRole("region", { name: by === "client" ? "vm0" : "From agents" });
    expect(within(group).getByRole("link", { name: /^Artifact a2,.*[Ss]tarred/ })).toBeTruthy();
  });

  it("opens far enough for the artifact beside the sidebar", async () => {
    const t = setup([...session(8, "a"), ...session(1, "o", { updated_at: NOW - 5 * DAY })]);
    const view = renderWith(<Sidebar currentId="a7" />, t.services);
    await waitFor(() => expect(rows()).toContain("a7"));
    view.unmount();
    renderWith(<Sidebar currentId="o1" />, t.services);
    await waitFor(() => expect(rows()).toContain("o1"));
    // Its row stays when you fold what is around it.
    press(/^Older sessions/);
    expect(rows()).toContain("o1");
    press(/^vm0/);
    expect(rows()).toEqual(["o1"]);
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
    expect(line.textContent).toBe("Older sessions · 2 · 1 unread");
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
  it("marks a sidebar answer Done under its date heading without moving either row", async () => {
    groupByPref.set("date");
    const t = setup(session(2, "a", { needs_you: true, open_questions: 1 }));
    renderWith(<Sidebar currentId="a1" />, t.services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    t.server.items[0] = { ...t.server.items[0]!, needs_you: false, open_questions: 0 };
    await t.reload();
    expect(rows()).toEqual(["a1", "a2"]);
    expect(screen.getByRole("link", { name: /^Artifact a1,/ }).textContent).toContain("Done");
    t.server.items[1] = { ...t.server.items[1]!, needs_you: false, open_questions: 0 };
    await t.reload();
    expect(screen.getByRole("link", { name: /^Artifact a2,/ }).textContent).toContain("Done");
    expect(screen.queryByText("Nothing needs you.")).toBeNull();
  });

  it("keeps answered rows as Done, says when nothing needs you, and drops what you archive", async () => {
    const t = setup(session(2, "a", { needs_you: true, open_questions: 1 }));
    renderWith(<LibraryPage />, t.services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    press(/^Needs you/);
    await waitFor(() => expect(t.services.library.getState().loading).toBe(false));
    t.server.items = t.server.items.map((i) => ({ ...i, needs_you: false, open_questions: 0 }));
    await t.reload();
    expect(rows()).toEqual(["a1", "a2"]);
    expect(screen.getByRole("link", { name: /^Artifact a1,.*Done,/ })).toBeTruthy();
    expect(screen.getByText("Nothing needs you.")).toBeTruthy();
    // A new request waits behind the button: then something does need you.
    t.server.items = [...t.server.items, ...session(1, "b", { needs_you: true })];
    await t.reload();
    expect(await screen.findByRole("button", { name: /^1 new artifact/ })).toBeTruthy();
    expect(screen.queryByText("Nothing needs you.")).toBeNull();
    press("More for Artifact a2");
    fireEvent.click(await screen.findByRole("menuitem", { name: /Archive/ }));
    await waitFor(() => expect(rows()).toEqual(["a1"]));
  });
});

describe("the open artifact", () => {
  const all = [...session(51, "a"), ...session(1, "o", { updated_at: NOW - 5 * DAY })];
  function far() {
    return makeServices({
      "GET /api/v1/library": (c) => {
        const q = new URL(c.url, "http://x").searchParams.get("q");
        return q ? libPage(all.filter((i) => i.title === q)) : libPage(all.slice(0, 50), { total: 52, matching: 52 }, "more");
      },
      "GET /api/v1/threads/a51": () => ({ body: { thread: all[50] } }),
    }).services;
  }

  it("has its row when it lies further down than what is loaded, also in a group you folded", async () => {
    renderWith(<Sidebar currentId="a51" />, far());
    await waitFor(() => expect(rows()).toEqual(["a1", "a2", "a3", "a4", "a5", "a51"]));
    press(/^vm0/);
    expect(rows()).toEqual(["a51"]);
    expect(screen.getByRole("link", { name: /^Artifact a51/ }).getAttribute("aria-current")).toBe("page");
  });

  it("keeps the separately fetched open row until the search answers", async () => {
    renderWith(<Sidebar currentId="a51" />, far());
    await waitFor(() => expect(rows()).toContain("a51"));
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "Artifact a1" } });
    expect(rows()).toContain("a51");
    await waitFor(() => expect(rows()).toEqual(["a1"]));
  });

  it("doesn't join the rows of a filter", async () => {
    const services = far();
    renderWith(<Sidebar currentId="a51" />, services);
    await waitFor(() => expect(rows()).toContain("a51"));
    act(() => services.library.setFilters((f) => ({ ...f, need: true })));
    await waitFor(() => expect(rows()).toHaveLength(50));
    expect(rows()).not.toContain("a51");
  });

  it("has its row under a session you closed to five", async () => {
    const t = setup(session(8, "a"));
    renderWith(<Sidebar currentId="a7" />, t.services);
    await waitFor(() => expect(rows()).toContain("a7"));
    act(() => t.services.library.closeBox("s:s_a"));
    expect(rows()).toEqual(["a1", "a2", "a3", "a4", "a5", "a7"]);
    // The button counts the rows that don't show yet.
    press("Show 2 more in Codex shop-web");
    expect(rows()).toHaveLength(8);
  });
});

describe("loading as you scroll", () => {
  const watched: (() => void)[] = [];
  beforeEach(() => {
    watched.length = 0;
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        constructor(private readonly tell: (es: { isIntersecting: boolean }[]) => void) {}
        observe = () => void watched.push(() => this.tell([{ isIntersecting: true }]));
        disconnect = () => undefined;
      },
    );
  });
  afterEach(() => vi.unstubAllGlobals());

  /** Two rows a page; the end of the list always shows, as when each page lands in a folded session. */
  function pages(all: LibraryItem[]) {
    const made = makeServices({
      "GET /api/v1/library": (c) => {
        const from = Number(new URL(c.url, "http://x").searchParams.get("cursor") ?? 0);
        return libPage(all.slice(from, from + 2), { total: all.length }, from + 2 < all.length ? String(from + 2) : undefined);
      },
    });
    return made.services;
  }
  async function look() {
    for (let n = 0; n < 12; n++) {
      const last = watched.at(-1);
      watched.length = 0;
      await act(async () => last?.());
    }
  }

  it("goes on past a long session until another computer's recent work is there", async () => {
    const other = libItem("c1", {
      machine_id: "m2",
      machine: "macbook",
      groups: { client: "m:m2", author: "agents" },
      updated_at: NOW - 99,
    });
    renderWith(<LibraryPage />, pages([...session(9, "a"), other]));
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    await look();
    expect(rows()).toContain("c1");
  });

  it("doesn't read the whole library when only older work follows", async () => {
    const services = pages([...session(3, "a"), ...session(30, "o", { updated_at: NOW - 5 * DAY })]);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    await look();
    expect(services.library.getState().items.length).toBeLessThanOrEqual(6);
    expect(screen.getByRole("button", { name: "Load more" })).toBeTruthy();
  });

  it("says how much is loaded when a page lands in folded sessions", async () => {
    const services = pages([...session(2, "a"), ...session(30, "o", { updated_at: NOW - 5 * DAY })]);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Artifact a1,/ });
    await look();
    const before = rows();
    const loaded = () => services.library.getState().view.pages.length;
    const had = loaded();
    fireEvent.click(screen.getByRole("button", { name: "Load more" }));
    await waitFor(() => expect(loaded()).toBe(had + 2));
    expect(rows()).toEqual(before);
    expect(await screen.findByText(`${had + 2} of 32 loaded, the oldest from 5 d ago`)).toBeTruthy();
  });
});

it("a double click on Show more opens no artifact", async () => {
  const t = setup(session(8, "a"));
  renderWith(<LibraryPage />, t.services);
  await screen.findByRole("link", { name: /^Artifact a1,/ });
  press("Show 3 more in Codex shop-web");
  // The second click lands on the row that came under the pointer.
  fireEvent.click(screen.getByRole("link", { name: /^Artifact a6,/ }), { detail: 2 });
  expect(location.pathname).toBe("/");
  fireEvent.click(screen.getByRole("link", { name: /^Artifact a6,/ }), { detail: 1 });
  expect(location.pathname).toBe("/a/a6");
});
