import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { groupByPref } from "../../app/prefs.ts";
import { beforeAll, beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { draftsChanged } from "../../app/drafts.ts";
import { dropUnsentNote, keepUnsentNote, storedNote } from "../../app/keptNotes.ts";
import { words } from "../../app/unsentStore.ts";
import { forgetWords, unsavedKept } from "../../app/unsentWords.ts";
import { onKeptDrawing } from "../artifact/drawing/keptRequests.ts";
import { navigate, usePath } from "../../app/router.tsx";
import { endSearches } from "../../app/searchAddress.ts";
import type { Event as ChangeEvent } from "@cadenza/app-transport/api";
import { withTabLocks } from "../artifact/test/tabLocks.ts";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import "../../app/test/screens.ts";

const routes = {
  "GET /api/v1/library": () => libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }), libItem("t2")]),
  "POST /api/v1/artifacts/t1/star": () => ({ body: {} }),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
};

function queries(f: ReturnType<typeof makeServices>["f"]) {
  return f.of("GET", "/api/v1/library").map((c) => new URL(c.url, "http://x").searchParams);
}

const resultLine = () => document.querySelector(".lt-sub[role=status]"); // a menu that loads has a status too
beforeAll(async () => void (await loadLate())); // a test here presses the menus at once
beforeEach(() => history.replaceState(null, "", "/"));

describe("full-page library", () => {
  it("says whose artifact a row is and what you may do with it", async () => {
    const from = { id: "o_mai", handle: "mai", name: "Mai", server: "c.test" };
    const theirs = libItem("t1", { title: "Trip", author: "shared", role: "view", from });
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([theirs]) });
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("link", { name: /^Trip, from Mai, .*You can view it/ });
    expect(row.getAttribute("href")).toBe("/a/t1");
    expect(row.querySelector(".from")?.textContent).toBe("Mai");
    expect(row.querySelector(".see")?.textContent).toBe("Can view");
  });

  it("says that a copy is one and who sent it, and how many people can open yours", async () => {
    const from = { id: "o_mai", handle: "mai", name: "Mai Tran" };
    const copy = libItem("c1", { title: "Trip", author: "shared", from, shared_url: "https://home.example/s/slug-1" });
    const mine = libItem("t2", { title: "Offer", author: "owner", access: { mode: "only_you", grants: 0 }, shared_with: 3 });
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([copy, mine]) });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: /^Trip, from Mai Tran, .*A copy, / })).toBeTruthy();
    expect(screen.getByText("Mai Tran")).toBeTruthy();
    expect(screen.getByText("Copy")).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Offer.*Who can see it: you, 3 people/ })).toBeTruthy();
    expect(screen.queryByText("Only you")).toBeNull();
  });

  it.each([false, true])("lists a new drawing that waits on this device and opens it (otherwise empty: %s)", async (empty) => {
    const kept = (title: string) =>
      JSON.stringify({ title, version: 0, retry: "r", changed: Date.now(), scene: { elements: [], files: {} } });
    words.keep("home", "drawing", "new", kept("Harbour"));
    words.keep("home", "drawing", "copy/p_1", kept(""));
    // Not a row of its own: a drawing the library lists already.
    words.keep("home", "drawing", "t2", kept("Listed"));
    onTestFinished(() => forgetWords());
    const asked: string[] = [];
    onTestFinished(onKeptDrawing(({ name }) => asked.push(name)));
    const { services } = makeServices(empty ? { ...routes, "GET /api/v1/library": () => libPage([]) } : routes);
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("button", { name: "Harbour, not saved" });
    expect(row.textContent).toContain("Drawing · not saved");
    expect(screen.getByRole("button", { name: "Untitled drawing, not saved" })).toBeTruthy();
    expect(screen.queryByRole("button", { name: /Listed/ })).toBeNull();
    expect(screen.queryByText("Nothing here yet.")).toBeNull();
    fireEvent.click(row);
    expect(asked).toEqual(["new"]);
    act(() => {
      words.drop("home", "drawing", "new");
      unsavedKept();
    });
    expect(screen.queryByRole("button", { name: "Harbour, not saved" })).toBeNull();
  });

  it.each([
    ["without tab locks", (run: () => Promise<void>) => run(), 0],
    ["with them", withTabLocks, 1],
  ] as const)(
    "lists later strokes of a stored drawing in its own row, or by themselves while it isn't in the list, %s",
    (_, locks, extra) =>
      locks(async () => {
        const kept = (id: string, title: string) =>
          JSON.stringify({ id, title, version: 1, retry: "r", changed: Date.now(), scene: { elements: [], files: {} } });
        onTestFinished(() => forgetWords());
        const list = [libItem("t1", { title: "Harbour", kind: "drawing" }), libItem("t2", { title: "Plan", kind: "drawing" })];
        const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage(list) });
        renderWith(<LibraryPage />, services);
        const row = await screen.findByRole("link", { name: /^Harbour/ });
        // Another tab keeps it: this one hears of it from the browser.
        words.keep("home", "drawing", "copy/t1", kept("t1", "Harbour"));
        words.keep("home", "drawing", "copy/t9", kept("t9", "Archived"));
        act(() => void window.dispatchEvent(new StorageEvent("storage", { key: words.nameOf("home", "drawing", "copy/t1") })));
        expect(await screen.findByRole("button", { name: "Archived, not saved" })).toBeTruthy();
        expect(screen.queryAllByRole("button", { name: "Harbour, not saved" })).toHaveLength(extra);
        expect(row.textContent?.includes("Not saved")).toBe(!extra);
        expect(screen.getByRole("link", { name: /^Plan/ }).textContent).not.toContain("Not saved");
      }),
  );

  it("says beside the sign that somebody was invited, once, and has the sign of people as soon as somebody can let themselves in", async () => {
    const access = { mode: "only_you" as const, grants: 0 };
    const rows = [
      libItem("t3", { title: "Mine", author: "owner", access }),
      libItem("t4", { title: "Linked", author: "owner", access, links: 1 }),
      libItem("t1", { title: "Offer", author: "owner", access, invited: 1 }),
      libItem("t2", { title: "Plan", author: "owner", access, shared_with: 2, invited: 1 }),
    ];
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage(rows) });
    renderWith(<LibraryPage />, services);
    const offer = await screen.findByRole("link", { name: /^Offer.*1 invited/ });
    expect(offer.querySelector(".see")?.textContent).toBe("1 invited");
    const plan = screen.getByRole("link", { name: /^Plan.*2 people, 1 invited/ });
    const linked = screen.getByRole("link", { name: /^Linked.*you, 1 open link/ });
    const sign = (row: HTMLElement) => row.querySelector(".see svg")?.innerHTML;
    expect(linked.querySelector(".see")?.textContent).toBe("");
    expect([sign(offer), sign(linked)]).toEqual([sign(plan), sign(plan)]);
    expect(sign(screen.getByRole("link", { name: /^Mine/ }))).not.toBe(sign(plan));
    expect([...plan.querySelectorAll(".ws > span")].map((w) => w.textContent)).toEqual(["2 people", "· 1 invited"]);
  });

  it.each([false, true])("lists a closed note but not one that only waits (otherwise empty: %s)", async (empty) => {
    const entry = (closed: boolean, title: string, id: string) => {
      const text = { title, body: "mine", files: [] };
      const state = { artifactId: id, newId: "d", revision: 0, baseVersion: 1, base: text, member: { handle: "long", name: "Long" } };
      return { scope: "home", note: `a:${id}`, at: 1, kept: { text, state, ...(closed && { closed: true }) } };
    };
    keepUnsentNote("one", entry(true, "Trip", "t_1"));
    keepUnsentNote("two", entry(false, "Waits", "t_2"));
    onTestFinished(() => forgetWords());
    const { services } = makeServices(empty ? { ...routes, "GET /api/v1/library": () => libPage([]) } : routes);
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("link", { name: "Trip, not saved" });
    expect(row.getAttribute("href")).toBe("/a/t_1/edit");
    expect(row.textContent).toContain("Not saved · Long no longer lets you edit it");
    expect(screen.queryByText("Nothing here yet.")).toBeNull();
    expect(screen.queryByText("Waits")).toBeNull();
    act(() => dropUnsentNote("home", "one", storedNote("home", "one")));
    expect(screen.queryByRole("link", { name: "Trip, not saved" })).toBeNull();
  });

  it("lists the artifacts with what needs you", async () => {
    const { services } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
    expect(screen.getByRole("link", { name: /^Artifact t2/ })).toBeTruthy();
  });

  it("shows a share request above the artifacts, with who sent it and the answers", async () => {
    const from = { id: "o_alex", handle: "alex", name: "Alex Le", server: "c.test" };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/shared": () => ({ body: { items: [{ id: "c1", from, state: "request", kind: "post", created_at: 0, updated_at: 0 }] } }),
    });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByText(/Alex Le wants to share an artifact/)).toBeTruthy();
    const search = screen.getByRole("searchbox", { name: "Find an artifact" });
    fireEvent.change(search, { target: { value: "missing" } });
    expect(screen.queryByText(/Alex Le wants to share an artifact/)).toBeNull();
    fireEvent.change(search, { target: { value: "" } });
    expect(await screen.findByText(/Alex Le wants to share an artifact/)).toBeTruthy();
    expect(screen.getByText("@alex on c.test")).toBeTruthy();
    for (const name of ["Accept once", "Always accept", "Decline", "Block and report"]) {
      expect(screen.getByRole("button", { name })).toBeTruthy();
    }
  });

  it("says what a filter shows right under the chips, and leaves share requests out of Archived", async () => {
    const from = { id: "o_alex", handle: "alex", name: "Alex Le", server: "c.test" };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/shared": () => ({ body: { items: [{ id: "c1", from, state: "request", kind: "post", created_at: 0, updated_at: 0 }] } }),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByText(/Alex Le wants to share an artifact/);
    act(() => services.library.setFilters((x) => ({ ...x, need: true })));
    const line = await screen.findByRole("button", { name: "Remove Needs you" });
    const request = screen.getByText(/Alex Le wants to share an artifact/);
    expect(line.compareDocumentPosition(request) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    act(() => services.library.setFilters((x) => ({ ...x, need: false, also: ["archived"] })));
    expect(screen.queryByText(/Alex Le wants to share an artifact/)).toBeNull();
  });

  it("says which computer can read a row only where it is another one", async () => {
    const access = { mode: "machine", machine: "macbook", grants: 0 };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () =>
        libPage([
          libItem("t1", { title: "Notes", machine: "macbook", starred: true, access } as never),
          libItem("t2", { title: "Plan", machine: "vm0", starred: true, access } as never),
        ]),
    });
    const { container } = renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Notes/ });
    const readers = (id: string) => container.querySelector(`[data-row="${id}"] .see`)?.textContent;
    expect([readers("t1"), readers("t2")]).toEqual(["", "Agents on macbook"]);
  });

  it("keeps the search in the address, so a reload brings it back", async () => {
    const { services } = makeServices(routes);
    const first = renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "kế hoạch 100%" } });
    expect(new URLSearchParams(location.search).get("q")).toBe("kế hoạch 100%");
    const address = location.href;
    first.unmount();
    history.replaceState(null, "", address);

    const { services: again, f } = makeServices(routes);
    renderWith(<LibraryPage />, again);
    expect(screen.getByRole<HTMLInputElement>("searchbox").value).toBe("kế hoạch 100%");
    await waitFor(() => expect(again.library.getState().ready).toBe(true));
    // The first page asked for is already the search's.
    expect(queries(f)[0]?.get("q")).toBe("kế hoạch 100%");
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "" } });
    expect(location.pathname + location.search).toBe("/");
  });

  it("keeps a search over a click on the library's name, and takes the one Back leads to", async () => {
    const { services } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    const input = screen.getByRole<HTMLInputElement>("searchbox");
    fireEvent.change(input, { target: { value: "plan" } });
    fireEvent.click(document.querySelector<HTMLElement>("a.brand")!);
    expect(input.value).toBe("plan");
    expect(location.search).toBe("?q=plan");
    history.replaceState(null, "", "/?q=older");
    act(() => void window.dispatchEvent(new PopStateEvent("popstate")));
    expect(input.value).toBe("older");
  });

  it("goes Back to a library without a search, from the library and from a file, and forgets the search", async () => {
    const { services, f } = makeServices(routes);
    // The app around the page, which stays while screens change.
    const App = () => <>{usePath() === "/" && <LibraryPage />}</>;
    renderWith(<App />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    const entry = (path: string) => {
      history.replaceState(null, "", path);
      act(() => void window.dispatchEvent(new PopStateEvent("popstate")));
    };
    const box = () => screen.getByRole<HTMLInputElement>("searchbox");
    fireEvent.change(box(), { target: { value: "plan" } });
    entry("/");
    expect([box().value, location.search]).toEqual(["", ""]);
    // What is typed there now is not taken for what Back led away from.
    fireEvent.change(box(), { target: { value: "note" } });
    expect(box().value).toBe("note");
    await waitFor(() => expect(location.search).toBe("?q=note"));

    // Back to a file, then to the library before it.
    act(() => navigate("/a/t1"));
    expect(screen.queryByRole("searchbox")).toBeNull();
    entry("/");
    expect([box().value, location.search]).toEqual(["", ""]);
    await waitFor(() => expect(queries(f).at(-1)?.get("q") ?? "").toBe(""));

    // By a link it is another visit, with the search there is.
    fireEvent.change(box(), { target: { value: "plan" } });
    act(() => navigate("/a/t1"));
    act(() => navigate("/"));
    await waitFor(() => expect(location.search).toBe("?q=plan"));
    expect(box().value).toBe("plan");
  });

  it("keeps the page and what you typed when the browser takes no more address changes for now", async () => {
    renderWith(<LibraryPage />, makeServices(routes).services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    const input = screen.getByRole<HTMLInputElement>("searchbox");
    vi.useFakeTimers();
    const put = vi.spyOn(history, "replaceState");
    try {
      fireEvent.change(input, { target: { value: "pl" } });
      put.mockImplementation(() => {
        throw new DOMException("Attempt to use history.replaceState() more than 100 times per 10 seconds", "SecurityError");
      });
      vi.advanceTimersByTime(1000);
      fireEvent.change(input, { target: { value: "pla" } });
      fireEvent.change(input, { target: { value: "plan" } });
      act(() => void vi.advanceTimersByTime(1000));
      expect(input.value).toBe("plan");
      expect(location.search).toBe("?q=pl");
      put.mockRestore();
      act(() => void vi.advanceTimersByTime(1000));
      expect(input.value).toBe("plan");
      expect(location.search).toBe("?q=plan");
    } finally {
      put.mockRestore();
      vi.useRealTimers();
    }
  });

  it("changes the address a few times a second at most while a key is held", async () => {
    renderWith(<LibraryPage />, makeServices(routes).services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    const input = screen.getByRole<HTMLInputElement>("searchbox");
    vi.useFakeTimers();
    const put = vi.spyOn(history, "replaceState");
    try {
      // 10 seconds of a held key. Safari takes 100 changes in that time, and opening an artifact is one of them.
      for (let n = 1; n <= 250; n++) {
        fireEvent.change(input, { target: { value: "a".repeat(n) } });
        act(() => void vi.advanceTimersByTime(40));
      }
      expect(put.mock.calls.length).toBeLessThan(50);
      act(() => void vi.advanceTimersByTime(1000));
      expect(location.search).toBe(`?q=${"a".repeat(250)}`);
    } finally {
      put.mockRestore();
      vi.useRealTimers();
    }
  }, 30_000); // 250 letters into the whole page: seconds of work, more on a busy machine

  it("leaves the whole search in the address when you go on right after typing", async () => {
    renderWith(<LibraryPage />, makeServices(routes).services);
    const input = await screen.findByRole("searchbox");
    vi.useFakeTimers();
    let left = "";
    const push = vi.spyOn(history, "pushState").mockImplementation(() => void (left = location.search));
    try {
      fireEvent.change(input, { target: { value: "p" } });
      fireEvent.change(input, { target: { value: "plan" } });
      expect(location.search).toBe("?q=p");
      act(() => navigate("/settings"));
      expect(left).toBe("?q=plan");
    } finally {
      push.mockRestore();
      vi.useRealTimers();
    }
  });

  it("doesn't take a search from before a sign-out, but one somebody opens", async () => {
    history.replaceState(null, "", "/?q=opened");
    const first = renderWith(<LibraryPage />, makeServices(routes).services);
    expect(screen.getByRole<HTMLInputElement>("searchbox").value).toBe("opened");
    const entry = history.state as unknown;
    endSearches();
    first.unmount();
    history.replaceState(entry, "", "/?q=opened");
    renderWith(<LibraryPage />, makeServices(routes).services);
    expect(screen.getByRole<HTMLInputElement>("searchbox").value).toBe("");
    expect(location.search).toBe("");
  });

  it("leaves no search in the address when you sign out", async () => {
    const { services } = makeServices(routes);
    const view = renderWith(<LibraryPage />, services);
    fireEvent.change(await screen.findByRole("searchbox"), { target: { value: "private words" } });
    expect(location.search).toBe("?q=private+words");
    view.unmount();
    expect(location.search).toBe("");
  });

  it("moves from search to the first result on ArrowDown", async () => {
    renderWith(<LibraryPage />, makeServices(routes).services);
    const first = await screen.findByRole("link", { name: /^Checkout redesign/ });
    const input = screen.getByRole("searchbox");
    input.focus();
    fireEvent.keyDown(input, { key: "ArrowDown" });
    expect(document.activeElement).toBe(first);
  });

  it("waits for the matching row when you press ArrowDown as you type", async () => {
    let searched = false;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem(searched ? "new" : "old")]),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Artifact old/ });
    searched = true;
    const input = screen.getByRole("searchbox");
    input.focus();
    fireEvent.change(input, { target: { value: "new" } });
    fireEvent.keyDown(input, { key: "ArrowDown" });
    const result = await screen.findByRole("link", { name: /^Artifact new/ });
    expect(document.activeElement === result).toBe(true);
  });

  it("asks the server again when you search or press a chip", async () => {
    const { services, f } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    expect(screen.getByPlaceholderText("Search")).toBeTruthy();
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "checkout" } });
    await waitFor(() => expect(queries(f).some((q) => q.get("q") === "checkout")).toBe(true));
    fireEvent.click(screen.getByRole("button", { name: /^Needs you/ }));
    await waitFor(() => expect(queries(f).some((q) => q.get("need") === "true" && q.get("q") === "checkout")).toBe(true));
  });

  it("shows the result line as a status while filtering; Clear turns filters off and puts you in search", async () => {
    const { services } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: /^Needs you/ }));
    await waitFor(() => expect(resultLine()?.textContent).toMatch(/Needs you/));
    fireEvent.click(screen.getByRole("button", { name: "Clear" }));
    expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find an artifact" }));
  });

  it("keeps the last count until the answer to a search is in", async () => {
    let answer: (() => void) | undefined;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => {
        const q = new URL(c.url, "http://x").searchParams.get("q");
        const page = libPage([libItem("t1", { title: "Checkout redesign" })], { matching: q ? 1 : 2, total: 2 });
        return q ? new Promise((ok) => (answer = () => ok(page))) : page;
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "check" } });
    await waitFor(() => expect(answer).toBeTruthy());
    expect(resultLine()?.textContent).not.toMatch(/of 2/);
    act(() => answer!());
    await waitFor(() => expect(resultLine()?.textContent).toMatch(/1 of 2 match “check”/));
  });

  it("does not put the previous agent's count next to a new agent while offline", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => {
        if (c.url.includes("agent=gemini")) throw new TypeError("offline");
        return libPage([libItem("a", { title: "Plan", agent: "codex" })], { matching: 1, total: 3 });
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Plan/ });
    const choose = (agent: string) => act(() => services.library.setFilters((f) => ({ ...f, agent })));
    choose("codex");
    await waitFor(() => expect(resultLine()?.textContent).toMatch(/1 of 3.*Codex/));
    choose("gemini");
    await waitFor(() => expect(services.library.getState().error).toBeTruthy());
    expect(resultLine()?.textContent).toContain("Gemini");
    expect(resultLine()?.textContent).not.toContain("1 of 3");
  });

  it("reads out no count for a search that failed", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => {
        if (new URL(c.url, "http://x").searchParams.get("q")) throw new TypeError("offline");
        return routes["GET /api/v1/library"]();
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "missing" } });
    await waitFor(() => expect(services.library.getState().error).toBeTruthy());
    expect(resultLine()!.textContent).not.toMatch(/match “missing”/);
  });

  it("folds a machine group from its heading, and keeps it folded", async () => {
    groupByPref.set("client");
    onTestFinished(() => groupByPref.set("date"));
    const { services } = makeServices(routes);
    const view = renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    const heading = screen.getByRole("button", { name: /^vm0/ });
    expect(heading.getAttribute("aria-expanded")).toBe("true");
    fireEvent.click(heading);
    expect(screen.queryByRole("link", { name: /^Checkout redesign/ })).toBeNull();
    view.unmount();
    renderWith(<LibraryPage />, makeServices(routes).services);
    const again = await screen.findByRole("button", { name: /^vm0/ });
    expect(again.getAttribute("aria-expanded")).toBe("false");
    fireEvent.click(again);
    expect(await screen.findByRole("link", { name: /^Checkout redesign/ })).toBeTruthy();
  });

  it("lists drafts of new canvases in Yours, and opens the editor on them", async () => {
    const draft = { id: "d1", title: "", updated_at: Date.now() };
    const published = { ...draft, id: "d2", title: "Edit of a canvas", artifact_id: "t9" };
    const { services } = makeServices({ ...routes, "GET /api/v1/drafts": () => ({ body: { drafts: [draft, published] } }) });
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("link", { name: "Untitled note, Only you" });
    expect(row.getAttribute("href")).toBe("/new/d1");
    expect(screen.queryByRole("link", { name: /Edit of a canvas/ })).toBeNull();
  });

  it("calls a draft without a title by its first line", async () => {
    const draft = { id: "d1", title: "", first_line: "Zebra1", updated_at: Date.now() };
    const { services } = makeServices({ ...routes, "GET /api/v1/drafts": () => ({ body: { drafts: [draft] } }) });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: "Zebra1, Only you" })).toBeTruthy();
  });

  it.each([
    ["finds a draft by its words", true],
    ["shows no draft for a search an older server doesn't make", false],
  ])("%s", async (_, searched) => {
    const draft = { id: "d1", title: "", first_line: "Zebra1", updated_at: Date.now() };
    const { services, f } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/drafts": () => ({ body: { drafts: [draft], ...(searched && { searched }) } }),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: "Zebra1, Only you" });
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "milk" } });
    await waitFor(() => expect(f.calls.some((c) => c.url.includes("/api/v1/drafts?q=milk"))).toBe(true));
    if (searched) {
      expect(await screen.findByRole("link", { name: "Zebra1, Only you" })).toBeTruthy();
      expect(resultLine()!.textContent).toMatch(/^1 of \d+ match “milk”/);
    } else expect(await screen.findByText("Nothing matches “milk”.")).toBeTruthy();
    expect(screen.queryAllByRole("link", { name: "Zebra1, Only you" })).toHaveLength(searched ? 1 : 0);
  });

  it("searches the drafts again by itself when the server asked to wait", async () => {
    const draft = { id: "d1", title: "Zebra", updated_at: Date.now() };
    let searches = 0;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/drafts": ({ url }) => {
        if (url.includes("q=milk") && ++searches === 1)
          return { status: 429, body: { error: { kind: "rate_limited", message: "too many attempts", retry_after: 1 } } };
        return { body: { drafts: [draft], searched: true } };
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: "Zebra, Only you" });
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "milk" } });
      await act(() => vi.advanceTimersByTimeAsync(700));
      expect(searches).toBe(1);
      expect(screen.queryByRole("link", { name: "Zebra, Only you" })).toBeNull();
      await act(() => vi.advanceTimersByTimeAsync(1500));
      expect(searches).toBe(2);
      expect(screen.getByRole("link", { name: "Zebra, Only you" })).toBeTruthy();
    } finally {
      vi.useRealTimers();
    }
  });

  it.each(["before", "after"])("has the same size with and without a search, opened %s it", async (when) => {
    const draft = { id: "d1", title: "Zebra", updated_at: Date.now() };
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": ({ url }) =>
        url.includes("q=milk") ? libPage([], { matching: 0, total: 30 }) : libPage([libItem("t1")], { matching: 30, total: 30 }),
      "GET /api/v1/drafts": ({ url }) => ({
        body: url.includes("q=milk") ? { drafts: [draft], searched: true } : { drafts: [draft, { ...draft, id: "d2", title: "Plan" }] },
      }),
    });
    const search = (q: string) => act(async () => services.library.setFilters((f) => ({ ...f, q })));
    const size = () => document.querySelector(".lt-n")?.textContent;
    if (when === "after") await search("milk");
    renderWith(<LibraryPage />, services);
    await waitFor(() => expect(size()).toBe("32"), { timeout: 2000 });
    if (when === "before") await search("milk");
    await waitFor(() => expect(document.querySelector(".lt-sub")!.textContent).toMatch(/^1 of 32 match “milk”/));
    expect(size()).toBe("32");
    await search("");
    await screen.findByRole("link", { name: "Zebra, Only you" });
    expect(size()).toBe("32");
  });

  it("keeps a draft's lines together, beside where a thumbnail goes", async () => {
    const draft = { id: "d_1", title: "Layout", updated_at: Date.now() };
    const { services } = makeServices({ ...routes, "GET /api/v1/drafts": () => ({ body: { drafts: [draft] } }) });
    renderWith(<LibraryPage />, services);
    const text = (await screen.findByText("Layout")).closest(".rtx");
    expect([".from", ".type", ".wait"].map((s) => text?.querySelector(s)?.textContent)).toEqual(["You", "Note", "Draft · not published"]);
    expect(text?.parentElement?.className).toBe("row");
  });

  it("doesn't ask for notes being written in a search when there are none", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    onTestFinished(() => void vi.useRealTimers());
    const { services, f } = makeServices({ ...routes, "GET /api/v1/drafts": () => ({ body: { drafts: [] } }) });
    renderWith(<LibraryPage />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/drafts")).toHaveLength(1));
    fireEvent.change(screen.getByRole("searchbox", { name: "Find an artifact" }), { target: { value: "milk" } });
    await waitFor(() => expect(f.calls.some((c) => c.url.includes("q=milk"))).toBe(true));
    await act(() => vi.advanceTimersByTimeAsync(1000));
    expect(f.calls.filter((c) => c.url.includes("/api/v1/drafts"))).toHaveLength(1);
  });

  it("groups your uploads and drafts under the phone or browser they came from", async () => {
    groupByPref.set("client");
    onTestFinished(() => groupByPref.set("date"));
    const upload = (id: string, title: string, client: string) =>
      libItem(id, {
        title,
        author: "yours",
        client_id: `d_${id}`,
        client_name: client,
        groups: { client: `c:${client}`, author: "yours" },
      });
    const drafts = [
      { id: "d1", title: "Phone notes", updated_at: Date.now(), client_id: "d_u1", client_name: "Pixel 9" },
      { id: "d2", title: "Tablet notes", updated_at: Date.now(), client_id: "d_x", client_name: "Galaxy Tab" },
      { id: "d3", title: "Old notes", updated_at: Date.now() },
    ];
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([upload("u1", "Receipt", "Pixel 9"), upload("u2", "Spec", "Chrome on macOS"), libItem("t1")]),
      "GET /api/v1/drafts": () => ({ body: { drafts } }),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: "Tablet notes, Only you" });
    const names = screen.getAllByRole("region").map((r) => r.getAttribute("aria-label"));
    expect(names.filter((n) => n !== "Recent")).toEqual(["Yours", "Chrome on macOS", "Galaxy Tab", "Pixel 9", "vm0"]);
    const under = (name: string) => [...screen.getByRole("region", { name }).querySelectorAll(".ttl")].map((e) => e.textContent);
    expect(under("Yours")).toEqual(["Old notes"]);
    expect(under("Pixel 9")).toEqual(["Phone notes", "Receipt"]);
    expect(under("Galaxy Tab")).toEqual(["Tablet notes"]);
    expect(under("Chrome on macOS")).toEqual(["Spec"]);
  });

  it("shows drafts in Yours when there are no artifacts yet", async () => {
    const draft = { id: "d1", title: "Draft one", updated_at: Date.now() };
    const { services } = makeServices({
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/drafts": () => ({ body: { drafts: [draft] } }),
    });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByRole("link", { name: "Draft one, Only you" })).toBeTruthy();
    expect(screen.queryByText(/Nothing here yet/)).toBeNull();
  });

  it("keeps drafts on screen when the server goes away and there are no artifacts", async () => {
    let down = false;
    const { services } = makeServices({
      "GET /api/v1/library": () => {
        if (down) throw new Error("down");
        return libPage([]);
      },
      "GET /api/v1/drafts": () => ({ body: { drafts: [{ id: "d1", title: "Plan", updated_at: Date.now() }] } }),
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: "Plan, Only you" });
    down = true;
    await act(() => services.library.reload());
    expect(services.library.getState().error).toBeTruthy();
    expect(screen.getByRole("link", { name: "Plan, Only you" })).toBeTruthy();
    expect(screen.getByText("Can't reach the server. Showing what was loaded before.")).toBeTruthy();
  });

  it("reads the drafts again after one changes on another device, and when a change may have been missed", async () => {
    let drafts: unknown[] = [];
    const { services, f } = makeServices({ ...routes, "GET /api/v1/drafts": () => ({ body: { drafts } }) });
    const told = new Set<(e?: ChangeEvent) => void>();
    const tell = (e?: ChangeEvent) => act(() => told.forEach((hear) => hear(e)));
    const onChange: typeof services.onChange = (hear) => {
      told.add(hear);
      return () => told.delete(hear);
    };
    renderWith(<LibraryPage />, { ...services, onChange });
    await waitFor(() => expect(f.of("GET", "/api/v1/drafts")).toHaveLength(1));
    drafts = [{ id: "d2", title: "From the phone", updated_at: Date.now() }];
    tell({ seq: 1, kind: "draft.changed", at: 1 });
    expect(await screen.findByRole("link", { name: "From the phone, Only you" })).toBeTruthy();
    tell({ seq: 2, kind: "post.added", at: 2 });
    drafts = [];
    tell();
    await waitFor(() => expect(screen.queryByRole("link", { name: /From the phone/ })).toBeNull());
    expect(f.of("GET", "/api/v1/drafts")).toHaveLength(3);
  });

  it.each([true, false])("restores only unchanged drafts after search when offline (discarded: %s)", async (discarded) => {
    const draft = { id: "d1", title: "Plan", updated_at: 1 };
    let drafts = [draft];
    let offline = false;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/drafts": () => {
        if (offline) throw new TypeError("offline");
        return { body: { drafts } };
      },
    });
    renderWith(<LibraryPage />, services);
    const plan = () => screen.queryByRole("link", { name: "Plan, Only you" });
    await waitFor(() => expect(plan()).toBeTruthy());
    const search = (q: string) => act(async () => services.library.setFilters((f) => ({ ...f, q })));
    await search("Checkout");
    expect(plan()).toBeNull();
    if (discarded) {
      drafts = [];
      await act(async () => draftsChanged());
    }
    offline = true;
    await search("");
    expect(!!plan()).toBe(!discarded);
  });

  it("refetches drafts after a draft changes", async () => {
    let drafts: unknown[] = [];
    const { services, f } = makeServices({
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/drafts": () => ({ body: { drafts } }),
    });
    renderWith(<LibraryPage />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/drafts")).toHaveLength(1));
    drafts = [{ id: "d2", title: "Fresh draft", updated_at: Date.now() }];
    act(() => draftsChanged());
    expect(await screen.findByRole("link", { name: "Fresh draft, Only you" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/drafts")).toHaveLength(2);
  });

  it("asks for the drafts again when the server can be reached again", async () => {
    let down = true;
    const answer = (body: unknown) => () => {
      if (down) throw new Error("down");
      return { body };
    };
    const { services } = makeServices({
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/drafts": answer({ drafts: [{ id: "d1", title: "Plan", updated_at: Date.now() }] }),
      "GET /api/v1/events": answer({ events: [], last: 1 }),
      "GET /api/v1/threads": answer({ threads: [] }),
    });
    renderWith(<LibraryPage />, services);
    services.sync.start();
    await waitFor(() => expect(services.sync.getState().connection).toBe("offline"));
    expect(screen.queryByRole("link", { name: /^Plan/ })).toBeNull();
    down = false;
    services.sync.stop();
    services.sync.start();
    expect(await screen.findByRole("link", { name: "Plan, Only you" })).toBeTruthy();
    services.sync.stop();
  });

  it("opens a row's ⋯ menu on right-click", async () => {
    const { services } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.contextMenu(row);
    expect(await screen.findByRole("menuitem", { name: "Copy id for agents" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Share" })).toBeTruthy();
    expect(screen.getByRole("menuitem", { name: "Agent access" })).toBeTruthy();
  });

  it("leaves Share out of the menu of a row that only holds a question", async () => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([libItem("t1", { title: "Retry or quarantine?", template: "decision", posts: 1 })]),
    });
    renderWith(<LibraryPage />, services);
    fireEvent.contextMenu(await screen.findByRole("link", { name: /^Retry or quarantine/ }));
    expect(await screen.findByRole("menuitem", { name: "Agent access" })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: "Share" })).toBeNull();
    expect(screen.getByText("Nothing to share yet")).toBeTruthy();
  });

  it("stars a row from its ⋯ menu", async () => {
    const { services, f } = makeServices(routes);
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: "More for Checkout redesign" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /Star/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(1));
  });

  it("archives a row from its ⋯ menu, and Filter → Archived asks for archived ones only", async () => {
    const { services, f } = makeServices({ ...routes, "POST /api/v1/threads/t1/status": () => ({ body: {} }) });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Checkout redesign/ });
    fireEvent.click(screen.getByRole("button", { name: "More for Checkout redesign" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Archive" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/status")[0]?.body).toEqual({ status: "archived" }));
    fireEvent.click(screen.getByRole("button", { name: /^Filter/ }));
    fireEvent.click(await screen.findByRole("menuitemcheckbox", { name: /^Archived/ }));
    await waitFor(() => expect(queries(f).some((q) => q.get("also") === "archived")).toBe(true));
  });

  it("opens a shared row on its copy link and hides Star", async () => {
    const shared = libItem("c_s1", {
      title: "Onboarding flow",
      author: "shared",
      shared_url: "https://home.example/s/slug-1",
      groups: { client: "shared", author: "shared" },
    });
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([shared]) });
    renderWith(<LibraryPage />, services);
    const row = await screen.findByRole("link", { name: /^Onboarding flow/ });
    expect(row.getAttribute("href")).toBe("https://home.example/s/slug-1");
    fireEvent.click(screen.getByRole("button", { name: "More for Onboarding flow" }));
    expect(await screen.findByRole("menuitem", { name: "Copy id for agents" })).toBeTruthy();
    expect(screen.queryByRole("menuitem", { name: /Star/ })).toBeNull();
    expect(screen.queryByRole("menuitem", { name: "Archive" })).toBeNull();
  });
});

it("links a shared row only to a page of a copy, and leaves it plain text otherwise", async () => {
  const urls = ["https://other.test/login", "cadenza://add-source?url=https://other.test", "javascript:x()", "https://home.example/s/ok"];
  const rows = urls.map((shared_url, i) => libItem(`c_${i}`, { title: `Copy ${i}`, author: "shared", shared_url }));
  const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage(rows) });
  renderWith(<LibraryPage />, services);
  const href = (i: number) => screen.queryByRole("link", { name: new RegExp(`^Copy ${i}`) })?.getAttribute("href");
  await screen.findByRole("link", { name: /^Copy 3/ });
  expect(urls.map((_, i) => href(i))).toEqual([undefined, undefined, undefined, "https://home.example/s/ok"]);
  expect(screen.getByRole("group", { name: /^Copy 0/ }).textContent).toContain("Copy 0");
  expect(screen.getByRole("button", { name: "More for Copy 0" })).toBeTruthy();
});

describe("empty states (U-39)", () => {
  it("says where artifacts come from when there are none", async () => {
    const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([]) });
    renderWith(<LibraryPage />, services);
    expect(await screen.findByText("Nothing here yet.")).toBeTruthy();
    expect(screen.getByText("cadenza post")).toBeTruthy();
    expect(screen.getByText(/Add a note or upload files with \+\./)).toBeTruthy();
    expect(screen.getByRole("link", { name: "pair a CLI" }).getAttribute("href")).toBe("/settings/clients?pair");
  });

  it.each(["client", "date"] as const)("with a CLI paired and grouping %s, says what to try next", async (group) => {
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": () => libPage([]),
      "GET /api/v1/machines": () => ({ body: { machines: [{ id: "m_1", name: "vm-03", last_seen_at: Date.now() }] } }),
    });
    services.library.setGroupBy(group);
    renderWith(<LibraryPage />, services);
    expect(await screen.findByText("Your CLI is paired.")).toBeTruthy();
    expect(screen.getByText(/Ask me in Cadenza whether to use the dark theme/)).toBeTruthy();
    expect(screen.queryByRole("link", { name: /pair a CLI/i })).toBeNull();
  });

  it("says in a search, also one without a result, that older artifacts are still read", async () => {
    const line = "Search is still catching up on older artifacts.";
    let reading = true;
    const { services } = makeServices({
      ...routes,
      "GET /api/v1/library": (c) => {
        const q = new URL(c.url, "http://x").searchParams.get("q");
        const page = libPage(q ? [] : [libItem("t1")]);
        return q && reading ? { body: { ...page.body, still_reading: true } } : page;
      },
    });
    renderWith(<LibraryPage />, services);
    await screen.findByRole("link", { name: /^Artifact t1/ });
    expect(screen.queryByText(line)).toBeNull();
    fireEvent.change(screen.getByRole("searchbox"), { target: { value: "refund" } });
    expect((await screen.findByText(line)).closest('[role="status"]')).toBeTruthy();
    reading = false;
    await act(() => services.library.reload());
    expect(screen.queryByText(line)).toBeNull();
  });
});

it("moves what is under Today to Yesterday at midnight, also when nothing else happens", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true, now: new Date(2026, 11, 28, 23, 58) });
  onTestFinished(() => void vi.useRealTimers());
  const { services } = makeServices({ ...routes, "GET /api/v1/library": () => libPage([libItem("t1", { updated_at: Date.now() })]) });
  renderWith(<LibraryPage />, services);
  await screen.findByRole("heading", { name: "Today" });
  // What the page still loads is drawn before midnight.
  await act(() => vi.advanceTimersByTimeAsync(60_000));
  await act(() => vi.advanceTimersByTimeAsync(2 * 60_000));
  expect(screen.queryByRole("heading", { name: "Today" })).toBeNull();
  expect(screen.getByRole("heading", { name: "Yesterday" })).toBeTruthy();
});

it("shows the usage notice at 80%", async () => {
  const { services } = makeServices({
    ...routes,
    "GET /api/v1/account/usage": () => ({
      body: { artifacts: 8000, max_artifacts: 10000, bytes: 0, max_bytes: 0, limits: { streams: 77 } },
    }),
  });
  renderWith(<LibraryPage />, services);
  await screen.findByText(/80%/);
  expect(screen.getByRole("link", { name: "Artifacts: 80% used · Settings" }).getAttribute("href")).toBe("/settings/account");
});
