import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { ToastView } from "@cadenza/ui-web";
import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { KeyProvider } from "../../app/keys.tsx";
import { groupByPref, singleKeysPref } from "../../app/prefs.ts";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";

const shared = libItem("c_s1", {
  title: "Onboarding flow",
  author: "shared",
  shared_url: "https://home.example/s/slug-1",
  groups: { client: "shared", author: "shared" },
});
const items = [
  libItem("t1", { title: "Checkout redesign" }),
  libItem("t2", { title: "Retry or quarantine?", template: "decision", posts: 1 }),
  libItem("t3", { title: "Old notes" }),
  shared,
];
let gone: string[] = [];
const routes = {
  "GET /api/v1/library": () => libPage(items.filter((i) => !gone.includes(i.id))),
  "POST /api/v1/threads/t2/status": () => {
    gone = ["t2"];
    return { body: {} };
  },
  "POST /api/v1/artifacts/t1/star": () => ({ body: {} }),
  "DELETE /api/v1/artifacts/t1/star": () => ({ body: {} }),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
};

// A test here presses the menus at once.
beforeAll(async () => void (await loadLate()));
beforeEach(() => {
  gone = [];
  history.replaceState(null, "", "/");
});
afterEach(() => singleKeysPref.set(true));

async function page(more: Record<string, () => unknown> = {}) {
  const made = makeServices({ ...routes, ...more });
  renderWith(
    <KeyProvider>
      <LibraryPage />
      <ToastView toaster={made.services.toaster} />
    </KeyProvider>,
    made.services,
  );
  await screen.findByRole("link", { name: /^Checkout redesign/ });
  return made;
}

/** Presses a key where focus is; a capital letter comes with shift. True when the app took it. */
const press = (key: string, extra: KeyboardEventInit = {}) =>
  !fireEvent.keyDown(document.activeElement ?? document.body, { key, shiftKey: key.length === 1 && key !== key.toLowerCase(), ...extra });
const row = (name: RegExp) => screen.getByRole("link", { name });
const at = () => document.activeElement?.getAttribute("data-row");

describe("the library from the keyboard", () => {
  it("j steps into the list from the page, then j k gg G and ctrl D U move in it", async () => {
    await page();
    expect(at()).toBeNull();
    press("j");
    expect(at()).toBe("t1");
    press("j");
    expect(at()).toBe("t2");
    press("k");
    press("k");
    expect(at()).toBe("t1");
    press("G");
    expect(at()).toBe("c_s1");
    press("j");
    expect(at()).toBe("c_s1");
    press("g");
    press("g");
    expect(at()).toBe("t1");
    press("d", { ctrlKey: true });
    expect(at()).toBe("c_s1");
    press("u", { ctrlKey: true });
    expect(at()).toBe("t1");
    press("ArrowDown");
    press("End");
    press("Home");
    expect(at()).toBe("t1");
  });

  it("reaches a draft row with the same keys, though it is no artifact", async () => {
    await page({ "GET /api/v1/drafts": () => ({ body: { drafts: [{ id: "d1", title: "Sketch", updated_at: Date.now() }] } }) });
    const draft = await screen.findByRole("link", { name: "Sketch, Only you" });
    press("j");
    expect(at()).toBe("t1");
    press("g");
    press("g");
    expect(document.activeElement).toBe(draft);
    for (const key of [".", "s", "S", "y"]) expect(press(key), key).toBe(false);
    press("j");
    expect(at()).toBe("t1");
    press("k");
    expect(document.activeElement).toBe(draft);
  });

  it("is one Tab stop: the row the keys last stood on", async () => {
    await page();
    expect(row(/^Checkout redesign/).tabIndex).toBe(0);
    press("j");
    press("j");
    await waitFor(() => expect(row(/^Retry or quarantine/).tabIndex).toBe(0));
    expect(row(/^Checkout redesign/).tabIndex).toBe(-1);
  });

  it("G from the page goes to the last row", async () => {
    await page();
    press("G");
    expect(at()).toBe("c_s1");
  });

  it("s stars the row and says so; a row shared with you has no star", async () => {
    const { f } = await page();
    press("j");
    press("s");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(1));
    // "Starred" is also a filter chip: look at the toast itself.
    await waitFor(() => expect(document.querySelector(".toast")?.textContent).toContain("Starred"));
    // The row keeps focus: the next key goes on from it.
    await waitFor(() => expect(at()).toBe("t1"));
    press("G");
    press("s");
    await act(async () => undefined);
    expect(f.calls.filter((c) => c.url.includes("/star"))).toHaveLength(1);
  });

  it("s says that the star may have gone through when no answer came, not to try again", async () => {
    await page({ "POST /api/v1/artifacts/t1/star": () => ({ status: 502 }) });
    press("j");
    press("s");
    await waitFor(() => expect(document.querySelector(".toast")?.textContent).toContain("may have gone through"));
  });

  it("S opens the artifact on Share; not for a question, never for what was shared with you", async () => {
    await page();
    press("j");
    press("S");
    expect(location.pathname + location.search).toBe("/a/t1?do=share");
    history.replaceState(null, "", "/");
    press("j");
    press("S");
    expect(await screen.findByText("Nothing to share yet")).toBeTruthy();
    expect(location.search).toBe("");
    press("G");
    expect(press("S")).toBe(false);
    expect(location.pathname + location.search).toBe("/");
  });

  it("y copies the row's link and says so", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    await page();
    press("j");
    press("y");
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(`${location.origin}/a/t1`));
    expect(await screen.findByText("Link copied")).toBeTruthy();
  });

  it(". opens the row's menu with focus in it, and esc gives the row focus back", async () => {
    await page();
    press("j");
    press(".");
    const menu = await screen.findByRole("menu");
    await waitFor(() => expect(menu.contains(document.activeElement)).toBe(true));
    fireEvent.keyDown(document.activeElement ?? menu, { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("menu")).toBeNull());
    await waitFor(() => expect(document.activeElement?.closest(".row, [data-row], li, .lib-list")).not.toBeNull());
  });

  it.each([
    ["f", "Filter"],
    [".", "More for Checkout redesign"],
  ])("%s from a row: esc gives that row focus back", async (key, menu) => {
    await page();
    press("j");
    expect(at()).toBe("t1");
    press(key);
    const open = await screen.findByRole("menu", { name: menu });
    await waitFor(() => expect(open.contains(document.activeElement)).toBe(true));
    press("Escape");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(at()).toBe("t1");
  });

  it("a menu opened with the mouse or from its own button gives the button focus back", async () => {
    await page();
    press("j");
    const filter = screen.getByRole("button", { name: "Filter" });
    // Safari leaves focus on the row when a button is clicked.
    fireEvent.pointerDown(filter);
    fireEvent.click(filter, { detail: 1 });
    const byMouse = await screen.findByRole("menu", { name: "Filter" });
    await waitFor(() => expect(byMouse.contains(document.activeElement)).toBe(true));
    press("Escape");
    expect(document.activeElement).toBe(filter);
    press("Enter");
    fireEvent.click(filter);
    const byButton = await screen.findByRole("menu", { name: "Filter" });
    await waitFor(() => expect(byButton.contains(document.activeElement)).toBe(true));
    press("Escape");
    expect(document.activeElement).toBe(filter);
  });

  it("gives focus to the row that takes the place of one that went away", async () => {
    await page();
    press("j");
    press("j");
    press(".");
    fireEvent.click(await screen.findByRole("menuitem", { name: /^Archive/ }));
    await waitFor(() => expect(screen.queryByRole("link", { name: /^Retry or quarantine/ })).toBeNull());
    await waitFor(() => expect(at()).toBe("t3"));
  });

  it("/ goes to search and f opens the filters", async () => {
    await page();
    press("/");
    expect(document.activeElement).toBe(screen.getByRole("searchbox", { name: "Find an artifact" }));
    // Typing is typing: keys do nothing in the field.
    expect(press("j")).toBe(false);
    expect(press("s")).toBe(false);
    fireEvent.keyDown(document.activeElement as HTMLElement, { key: "ArrowDown" });
    expect(at()).toBe("t1");
    press("f");
    expect(await screen.findByRole("menuitemcheckbox", { name: /^Archived/ })).toBeTruthy();
  });

  it("with single-key shortcuts off, the arrows still move and the letters do nothing", async () => {
    const { f } = await page();
    singleKeysPref.set(false);
    expect(press("j")).toBe(false);
    expect(at()).toBeNull();
    act(() => row(/^Checkout redesign/).focus());
    press("ArrowDown");
    expect(at()).toBe("t2");
    press("End");
    expect(at()).toBe("c_s1");
    press("Home");
    for (const k of ["s", "S", "y", ".", "f", "/"]) expect(press(k)).toBe(false);
    await act(async () => undefined);
    expect(f.calls.filter((c) => c.url.includes("/star"))).toHaveLength(0);
    expect(location.search).toBe("");
    expect(screen.queryByRole("menu")).toBeNull();
    expect(at()).toBe("t1");
  });

  describe("with Starred far above", () => {
    /** The rows of Starred are out of the window, all others in it. */
    beforeEach(() => {
      groupByPref.set("client");
      vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
        return new DOMRect(0, this.closest("section[aria-label=Starred]") ? -5000 : 100, 300, 60);
      });
      // Pressed again within a second and a half, s takes its own star back: here no time passes unless a test says so.
      vi.spyOn(performance, "now").mockReturnValue(1000);
    });
    afterEach(() => {
      groupByPref.set("date");
      vi.restoreAllMocks();
    });
    const stars = () => screen.queryByRole("region", { name: "Starred" })?.querySelectorAll("[data-row]").length ?? 0;
    const undo = async () => fireEvent.click(await screen.findByRole("button", { name: "Undo" }));

    it.each(["s", "the menu"])(
      "starring with %s stays where you read, and Undo gives the row its place and the focus back",
      async (how) => {
        await page();
        press("j");
        if (how === "s") press("s");
        else {
          press(".");
          fireEvent.click(await screen.findByRole("menuitem", { name: /^Star/ }));
        }
        await waitFor(() => expect(stars()).toBe(1));
        await waitFor(() => expect(at()).toBe("t2"));
        await undo();
        await waitFor(() => expect(at()).toBe("t1"));
        expect(stars()).toBe(0);
      },
    );

    it("s again takes the star back and touches no other artifact", async () => {
      const { f } = await page();
      press("j");
      press("s");
      await waitFor(() => expect(at()).toBe("t2"));
      press("s");
      await waitFor(() => expect(at()).toBe("t1"));
      expect(f.calls.filter((c) => c.url.includes("/star")).map((c) => c.method + c.url)).toEqual([
        "POST/api/v1/artifacts/t1/star",
        "DELETE/api/v1/artifacts/t1/star",
      ]);
      // Moved on yourself, s is for the row you are on.
      press("s");
      await waitFor(() => expect(at()).toBe("t2"));
      press("j");
      press("k");
      press("s");
      await waitFor(() => expect(f.calls.at(-1)?.url).toBe("/api/v1/artifacts/t2/star"));
    });

    it("after a pause s is for the focused row", async () => {
      const { f } = await page();
      press("j");
      press("s");
      await waitFor(() => expect(at()).toBe("t2"));
      vi.mocked(performance.now).mockReturnValue(3000);
      press("s");
      await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t2/star")).toHaveLength(1));
    });

    it.each([false, true])("s twice on a folded session reverses only its own star (earlier star: %s)", async (earlier) => {
      const old = { updated_at: Date.now() - 9 * 24 * 3600_000, starred: true };
      const rows = [
        libItem("t2", { title: "Recent", session_id: "s_new" }),
        ...(earlier ? [libItem("o0", { starred: true })] : []),
        libItem("o1", { ...old, session_id: "s_1", title: "Checkout redesign" }),
        libItem("o2", { ...old, session_id: "s_2" }),
        // Without a star: the session shows only as an old one, folded.
        libItem("o3", { ...old, starred: false, session_id: "s_1" }),
      ];
      const ok = () => ({ body: {} });
      const { f } = await page({
        "GET /api/v1/library": () => libPage(rows),
        "DELETE /api/v1/artifacts/o0/star": ok,
        "DELETE /api/v1/artifacts/o1/star": ok,
        "DELETE /api/v1/artifacts/o2/star": ok,
        "POST /api/v1/artifacts/o1/star": ok,
      });
      act(() => row(/^Checkout redesign/).focus());
      press("s");
      await waitFor(() => expect(at()).toBe("o2"));
      expect(document.activeElement?.getAttribute("tabindex")).toBe("0");
      press("s");
      expect(f.of("DELETE", "/api/v1/artifacts/o0/star")).toHaveLength(0);
      await waitFor(() => expect(stars()).toBe(earlier ? 3 : 2));
      expect(f.of("DELETE", "/api/v1/artifacts/o2/star")).toHaveLength(0);
      await waitFor(() => expect(at()).toBe("o1"));
    });
  });
});
