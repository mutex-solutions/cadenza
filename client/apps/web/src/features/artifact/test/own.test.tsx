import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, onTestFinished, vi } from "vitest";
import { KeyProvider } from "../../../app/keys.tsx";
import { navigate, usePath } from "../../../app/router.tsx";
import type { Services } from "../../../app/services.tsx";
import { libItem, libPage, makeServices, renderWith, thread } from "../../../app/test/helpers.tsx";
import LibraryPage from "../../library/LibraryPage.tsx";
import { AddMenu } from "../AddMenu.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { artifactMenu } from "../menuItems.ts";
import { matchRoute, redirectFor } from "../../../app/registry.ts";
import { artifactRoutes } from "../routes.tsx";
import { key, openArtifact, ownView, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));

const ok = () => ({ body: {} });

// A library that has the artifact again and again: only what the page tells its list makes the row go and come back.
const asking = [libItem("t1", { needs_you: true, updated_at: 2 }), libItem("t2", { needs_you: true, updated_at: 1 })];
const listed = { "GET /api/v1/library": () => libPage(asking) };

/** Loads the list under Needs you; answers with a check of its rows, none of them Done or behind the New button. */
async function needsYouList({ library }: Services) {
  library.setFilters((f) => ({ ...f, need: true }));
  await waitFor(() => expect(library.getState().items).toHaveLength(2));
  return (ids: string[]) =>
    waitFor(() => {
      const { items, view } = library.getState();
      expect({ shown: items.map((i) => i.id), done: view.done, waiting: view.waiting }).toEqual({ shown: ids, done: [], waiting: [] });
    });
}

describe("your own artifacts", () => {
  it("reads as yours, with Edit, Rename, Unpublish and Delete in the menu and no Comment", async () => {
    openArtifact(ownView("canvas"));
    await screen.findByRole("heading", { level: 1, name: "Copy rules" });
    expect(screen.getByRole("navigation", { name: "Where this is" }).textContent).toContain("Yours");
    expect(screen.getByText(/^Note · edited/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Edit" }));
    expect(location.pathname).toMatch(/\/edit$/);
    history.back();
    expect(screen.queryByText("Still working")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const labels = within(screen.getByRole("menu"))
      .getAllByRole("menuitem")
      .map((m) => m.textContent ?? "");
    for (const want of ["Edit", "Share", "Rename", "Unpublish", "Delete"]) expect(labels.some((l) => l.startsWith(want))).toBe(true);
    expect(labels.some((l) => l.startsWith("Comment"))).toBe(false);
  });

  it("renames with Undo", async () => {
    const { f } = openArtifact(ownView("upload"), { "POST /api/v1/artifacts/t1/rename": ok });
    await screen.findByRole("heading", { level: 1 });
    key("r");
    const dialog = screen.getByRole("dialog", { name: "Rename" });
    fireEvent.change(within(dialog).getByRole("textbox", { name: "Name" }), { target: { value: "Copy rules v2" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/rename")[0]?.body).toEqual({ title: "Copy rules v2" }));
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/rename")[1]?.body).toEqual({ title: "Copy rules" }));
  });

  it("unpublishes with Undo, and says so while unpublished", async () => {
    const { f } = openArtifact(ownView("canvas"), {
      "POST /api/v1/artifacts/t1/unpublish": () => ({ body: { closed: [{ id: "p1", host: "Team" }], closed_links: ["l1"], copies: 1 } }),
      "POST /api/v1/artifacts/t1/publish": ok,
    });
    await screen.findByRole("heading", { level: 1 });
    // u alone goes back: Unpublish takes the menu first.
    key("u");
    expect(f.of("POST", "/api/v1/artifacts/t1/unpublish")).toHaveLength(0);
    key(".");
    fireEvent.keyDown(screen.getByRole("menu", { name: "More" }), { key: "u" });
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/unpublish")).toHaveLength(1));
    expect(await screen.findByText("Unpublished. Its public page on Team is off. 1 share link is off. 1 sent copy stays.")).toBeTruthy();
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/publish")[0]?.body).toEqual({ open: ["p1", "l1"] }));
  });

  it("says when the text was last changed, not when it was unpublished or renamed", async () => {
    const view = ownView("canvas");
    const now = Date.now();
    view.thread.updated_at = now;
    view.posts.at(-1)!.created_at = now - 37 * 60_000;
    openArtifact(view);
    expect((await screen.findByText(/^Note · /)).textContent).toContain("edited 37 min ago");
  });

  it("offers Publish again on an unpublished one", async () => {
    const { f } = openArtifact(ownView("canvas", { unpublished: true }), {
      "POST /api/v1/artifacts/t1/publish": () => ({ body: { pages_off: 1, links_off: 2 } }),
    });
    expect(await screen.findByText(/^Hidden from agents\. Check public pages and links/)).toBeTruthy();
    expect(await screen.findByRole("button", { name: "Hidden from agents" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Publish again" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/publish")).toHaveLength(1));
    expect(await screen.findByText(/1 public page and 2 share links are still off/)).toBeTruthy();
    expect(f.of("POST", "/api/v1/artifacts/t1/publish")[0]?.body).toEqual({});
  });

  it("archives from the menu with Undo, and restores an archived one", async () => {
    const { f, services } = openArtifact(threadView("t1"), { "POST /api/v1/threads/t1/status": ok, ...listed });
    const inLibrary = await needsYouList(services);
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: /^Archive/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/status")[0]?.body).toEqual({ status: "archived" }));
    expect(await screen.findByText("Archived")).toBeTruthy();
    await inLibrary(["t2"]);
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/status")[1]?.body).toEqual({ status: "active" }));
    await inLibrary(["t1", "t2"]);
  });

  it("offers Restore on an archived artifact", async () => {
    const { f } = openArtifact(threadView("t1", { thread: thread("t1", { status: "archived" }) }), {
      "POST /api/v1/threads/t1/status": ok,
    });
    await screen.findByRole("heading", { level: 1 });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: /^Restore/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/status")[0]?.body).toEqual({ status: "active" }));
  });

  it("marks an archived artifact's page, with Restore there", async () => {
    const { f } = openArtifact(threadView("t1", { thread: thread("t1", { status: "archived" }) }), {
      "POST /api/v1/threads/t1/status": ok,
    });
    const note = await screen.findByRole("note");
    expect(note.textContent).toMatch(/^Archived\. It's hidden from the library. Find it under Library ⋯ → Archived\./);
    fireEvent.click(within(note).getByRole("button", { name: "Restore" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/status")[0]?.body).toEqual({ status: "active" }));
  });

  it("says which agent archived it and when", async () => {
    const at = Date.now() - 3 * 3_600_000;
    openArtifact(threadView("t1", { thread: thread("t1", { status: "archived" }), archived_by: { agent: "codex", at } }));
    expect((await screen.findByRole("note")).textContent).toContain("Archived by Codex · 3h. It's hidden from the library");
  });

  it("doesn't count as seen in Archived when its page is open, on screen or in a hidden tab", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      const seen = "/api/v1/artifacts/archived-seen";
      const { f } = openArtifact(
        threadView("t1", { thread: thread("t1", { status: "archived" }), archived_by: { agent: "codex", at: Date.now() } }),
        { [`POST ${seen}`]: ok },
      );
      await screen.findByRole("note");
      await act(() => vi.advanceTimersByTimeAsync(1000));
      expect(f.of("POST", seen)).toEqual([]);
    } finally {
      vi.useRealTimers();
    }
  });

  it("shows no archived mark on an artifact in the library, and its Archive hint names Library ⋯ → Archived", async () => {
    openArtifact(threadView("t1"), {});
    await screen.findByRole("heading", { level: 1 });
    expect(screen.queryByText(/It's hidden from the library/)).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const item = within(screen.getByRole("menu")).getByRole("menuitem", { name: /^Archive/ });
    expect(item.textContent).toContain("Find it under Library ⋯ → Archived");
  });

  it("deletes after asking, then goes to the library, with Undo", async () => {
    navigate("/a/t1");
    const { f, services } = openArtifact(ownView("upload"), {
      "DELETE /api/v1/artifacts/t1": () => ({ body: { restore_days: 7 } }),
      "POST /api/v1/artifacts/t1/restore": ok,
      ...listed,
    });
    const inLibrary = await needsYouList(services);
    await screen.findByRole("heading", { level: 1 });
    key("d");
    const dialog = screen.getByRole("dialog", { name: "Delete “Copy rules”?" });
    expect(document.activeElement?.textContent).toBe("Keep it");
    fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(f.of("DELETE", "/api/v1/artifacts/t1")).toHaveLength(1));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(screen.getByText("Deleted “Copy rules”. Copies elsewhere stay.")).toBeTruthy();
    await inLibrary(["t2"]);
    fireEvent.click(screen.getByRole("button", { name: "Undo" }));
    expect(await screen.findByText("“Copy rules” is back")).toBeTruthy();
    expect(f.of("POST", "/api/v1/artifacts/t1/restore")).toHaveLength(1);
    await inLibrary(["t1", "t2"]);
  });
});

describe("after Delete, from a row's menu", () => {
  it("is back where you were in the library, on the next row", async () => {
    history.replaceState(null, "", "/");
    const { services, f } = makeServices({
      "GET /api/v1/library": () => libPage([libItem("t0"), libItem("t1"), libItem("t2")]),
      "GET /api/v1/shared": () => ({ body: { items: [] } }),
      "GET /api/v1/threads/t1": () => ({ body: ownView("upload") }),
      "POST /api/v1/threads/t1/read": ok,
      "DELETE /api/v1/artifacts/t1": () => ({ body: { restore_days: 7 } }),
    });
    const Screen = () => (usePath() === "/" ? <LibraryPage /> : <ArtifactPage id="t1" />);
    renderWith(
      <KeyProvider>
        <Screen />
      </KeyProvider>,
      services,
    );
    await screen.findByRole("link", { name: /^Artifact t1/ });
    const scrolled = vi.fn();
    vi.stubGlobal("scrollTo", scrolled);
    onTestFinished(() => void vi.unstubAllGlobals());
    act(() => navigate("/a/t1?do=delete"));
    const dialog = await screen.findByRole("dialog", { name: "Delete “Copy rules”?" });
    scrolled.mockClear();
    fireEvent.click(within(dialog).getByRole("button", { name: "Delete" }));
    await waitFor(() => expect(location.pathname).toBe("/"));
    expect(f.of("DELETE", "/api/v1/artifacts/t1")).toHaveLength(1);
    // The browser's own Back keeps the place; a new visit would start at the top.
    expect(scrolled).not.toHaveBeenCalled();
    await waitFor(() => expect(document.activeElement?.getAttribute("data-row")).toBe("t2"));
  });
});

describe("routes and menus", () => {
  it.each([
    ["share", /^Share/],
    ["access", "Agent access"],
    ["rename", "Rename"],
    ["delete", "Delete “Copy rules”?"],
  ] as const)("opens the %s dialog from the row menu's ?do= address", async (action, dialogName) => {
    navigate(`/a/t1?do=${action}`);
    openArtifact(ownView("upload"));
    expect(await screen.findByRole("dialog", { name: dialogName })).toBeTruthy();
    expect(location.search).toBe("");
  });

  it.each(["decision", "options"])("has no Share for a standalone %s question", async (template) => {
    const v = threadView("t1");
    const ask = {
      ...v.posts[0]!,
      attachments: [{ index: 0, template, version: 1, data: { template, version: 1, slots: [] } }],
    };
    navigate("/a/t1?do=share");
    openArtifact({ ...v, posts: [ask] });
    expect(await screen.findByText("Nothing to share yet")).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    const labels = within(screen.getByRole("menu"))
      .getAllByRole("menuitem")
      .map((m) => m.textContent ?? "");
    expect(within(screen.getByRole("menu")).getByText("Nothing to share yet")).toBeTruthy();
    expect(labels.some((l) => l.startsWith("Share"))).toBe(false);
    expect(labels.some((l) => l.startsWith("Agent access"))).toBe(true);
    key("S");
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("matches the artifact paths", () => {
    const at = (path: string) => {
      const m = matchRoute(artifactRoutes.routes, path);
      return m && { name: m.route.name, ...m.params };
    };
    expect(at("/a/t_1")).toEqual({ name: "artifact", id: "t_1" });
    expect(at("/a/a%20b")).toEqual({ name: "artifact", id: "a b" });
    expect(at("/a/t_1/edit")).toEqual({ name: "edit", id: "t_1" });
    expect(at("/new")).toEqual({ name: "new-canvas" });
    expect(at("/settings")).toBeNull();
    expect(redirectFor(artifactRoutes.redirects ?? [], "/t/t_1")).toBe("/a/t_1");
  });

  it("builds the ⋯ menu for each kind", () => {
    const acts = {
      open: vi.fn(),
      edit: vi.fn(),
      copyId: vi.fn(),
      copyLink: vi.fn(),
      togglePublished: vi.fn(),
      toggleStar: vi.fn(),
      toggleArchived: vi.fn(),
    };
    const hints = (s: Parameters<typeof artifactMenu>[0]) => artifactMenu(s, acts).map((i) => i.hint);
    expect(hints({ own: false, heard: true, id: "t" })).toEqual(["c", "S", "y", "w", "s", "x", "i"]);
    expect(hints({ own: true, id: "t" })).toEqual(["S", "y", "w", "s", "x", "i", "r", "u", "d"]);
    expect(hints({ own: true, writable: true, id: "t" })).toEqual(["e", "S", "y", "w", "s", "x", "i", "r", "u", "d"]);
    const unpub = artifactMenu({ own: true, writable: true, unpublished: true, id: "t" }, acts).find((i) => i.hint === "u");
    expect(unpub?.label).toBe("Publish again");
    artifactMenu({ own: true, writable: true, id: "t" }, acts)
      .find((i) => i.hint === "d")
      ?.onSelect();
    expect(acts.open).toHaveBeenCalledWith("delete");
  });

  it("the + menu starts a canvas", async () => {
    const { services } = makeServices({});
    renderWith(<AddMenu />, services);
    fireEvent.click(screen.getByRole("button", { name: "Add a note or files" }));
    fireEvent.click(await screen.findByRole("menuitem", { name: /New note/ }));
    expect(location.pathname).toBe("/new");
    expect(screen.queryByRole("menu")).toBeNull();
  });
});

it.each([
  ["shows a name taken from the note's first line once, in the text", false, "sr-only"],
  ["shows a title somebody wrote, also when the first line says the same", true, ""],
])("%s", async (_, titled, look) => {
  const view = ownView("canvas", { title: "Shopping" });
  const posts = view.posts.map((p) => ({ ...p, title: "Shopping", summary: "Shopping\nmilk", summary_html: "<p>Shopping<br>milk</p>" }));
  openArtifact({ ...view, posts, titled });
  const heading = await screen.findByRole("heading", { level: 1, name: "Shopping" });
  expect(heading.className).toBe(look);
});
