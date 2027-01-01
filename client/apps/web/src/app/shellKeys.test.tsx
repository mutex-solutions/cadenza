import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { sidebarPref, singleKeysPref } from "./prefs.ts";
import { canGoBack, navigate } from "./router.tsx";
import { libItem, libPage, makeServices, renderWith, thread, type Routes } from "./test/helpers.tsx";
import "./test/screens.ts";

vi.mock("@cadenza/viewer", () => ({
  loadMissed: () => undefined,
  loadThrough: () => undefined,
  commentHeadings: () => ({ labels: [], show() {}, remove() {} }),
  renderPost: (el: HTMLElement) => {
    el.textContent = "viewer";
    return { element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, countHeadings() {}, show() {}, destroy() {} };
  },
}));

const artifact = (id: string, title: string) => ({
  [`GET /api/v1/threads/${id}`]: () => ({ body: { thread: thread(id, { title }), posts: [], questions: [], replies: [] } }),
  [`POST /api/v1/threads/${id}/read`]: () => ({ body: {} }),
  [`GET /api/v1/artifacts/${id}/access`]: () => ({ body: { artifact_id: id, rule: "follow", hidden: false, grants: [] } }),
  [`POST /api/v1/artifacts/${id}/star`]: () => ({ body: {} }),
});
const routes = (role = "owner"): Routes => ({
  "GET /api/v1/auth/methods": () => ({ body: { passkey: false, email_link: false, password: true } }),
  "GET /api/v1/version": () => ({ body: { server: "1.0.0", api: 1, min_cli_version: "1.0.0", setup_needed: false } }),
  "GET /api/v1/me": () => ({ body: { owner_id: "o", role } }),
  "GET /api/v1/threads": () => ({ body: { threads: [] } }),
  "GET /api/v1/library": () =>
    libPage([libItem("t1", { title: "Checkout redesign", needs_you: true, open_questions: 1 }), libItem("t2", { title: "Old notes" })]),
  ...artifact("t1", "Checkout redesign"),
  ...artifact("t2", "Old notes"),
  "GET /api/v1/access": () => ({ body: { level: 2 } }),
  "GET /api/v1/access-requests": () => ({ body: { requests: [] } }),
  "GET /api/v1/machines": () => ({ body: { machines: [] } }),
  "GET /api/v1/sessions": () => ({ body: { sessions: [] } }),
  "GET /api/v1/shared": () => ({ body: { items: [] } }),
});

beforeEach(() => {
  history.replaceState(null, "", "/");
  sidebarPref.set(true);
});

afterEach(() => {
  singleKeysPref.set(true);
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

async function app(role?: string) {
  const made = makeServices(routes(role));
  renderWith(<App />, made.services);
  await screen.findByRole("link", { name: /^Checkout redesign/ });
  return made;
}

/** Presses keys one after the other where focus is; a capital letter comes with shift. */
function press(...keys: string[]) {
  for (const key of keys) {
    const ctrl = key.startsWith("ctrl ");
    const k = ctrl ? key.slice(5) : key;
    act(
      () =>
        void fireEvent.keyDown(document.activeElement ?? document.body, {
          key: k,
          ctrlKey: ctrl,
          shiftKey: k.length === 1 && k !== k.toLowerCase(),
        }),
    );
  }
}
const focused = () => document.activeElement as HTMLElement;
const queries = (f: Awaited<ReturnType<typeof app>>["f"]) =>
  f.of("GET", "/api/v1/library").map((c) => new URL(c.url, "http://x").searchParams);

describe("g then a letter goes there, with focus on what the next key is for", () => {
  it("gs Settings, gc Devices, gh Shared with you, gl the library", async () => {
    await app();
    press("g", "s");
    expect(location.pathname).toBe("/settings");
    await waitFor(() => expect(focused().matches("nav[data-keylist] a[aria-current='page']")).toBe(true));
    press("g", "c");
    expect(location.pathname).toBe("/settings/clients");
    await waitFor(() => expect(focused().tagName).toBe("H1"));
    press("g", "h");
    expect(location.pathname).toBe("/shared");
    await waitFor(() => expect(focused().tagName).toBe("H1"));
    press("g", "l");
    expect(location.pathname).toBe("/");
    await waitFor(() => expect(focused().getAttribute("data-row")).toBe("t1"));
  });

  it("gi shows what needs you, gl everything again", async () => {
    const { f } = await app();
    press("g", "i");
    await waitFor(() => expect(queries(f).some((q) => q.get("need") === "true")).toBe(true));
    await waitFor(() => expect(focused().getAttribute("data-row")).toBe("t1"));
    const before = queries(f).length;
    press("g", "l");
    await waitFor(() => expect(queries(f).length).toBeGreaterThan(before));
    expect(queries(f).at(-1)?.get("need")).not.toBe("true");
  });

  it("gr shows Recently viewed", async () => {
    await app();
    press("g", "r");
    expect(await screen.findByRole("region", { name: "Recently viewed" })).toBeTruthy();
    await waitFor(() => expect(focused().closest(".lib-main")).not.toBeNull());
  });

  it("ga goes to Admin for an owner", async () => {
    await app();
    press("g", "a");
    await waitFor(() => expect(location.pathname).toBe("/admin"));
    await waitFor(() => expect(focused().matches("nav[data-keylist] a[aria-current='page']")).toBe(true));
    expect(focused().getAttribute("href")).toMatch(/^\/admin\//);
  });

  it("ga tells a member that Admin is not for them", async () => {
    await app("member");
    press("g", "a");
    expect(await screen.findByText("Admin is for owners and admins.")).toBeTruthy();
    expect(location.pathname).toBe("/");
  });
});

describe("open and back", () => {
  it("o opens the row with focus on the title; u goes back to the row", async () => {
    await app();
    press("j", "j");
    expect(focused().getAttribute("data-row")).toBe("t2");
    press("o");
    expect(location.pathname).toBe("/a/t2");
    const title = await screen.findByRole("heading", { level: 1, name: "Old notes" });
    await waitFor(() => expect(focused()).toBe(title));
    expect(canGoBack()).toBe(true);
    press("u");
    await waitFor(() => expect(location.pathname).toBe("/"));
    await waitFor(() => expect(focused().getAttribute("data-row")).toBe("t2"));
  });

  it("backspace and esc leave an artifact that was opened by its address", async () => {
    history.replaceState(null, "", "/a/t1");
    await app();
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    expect(canGoBack()).toBe(false);
    press("Backspace");
    expect(location.pathname).toBe("/");
    await waitFor(() => expect(focused().getAttribute("data-row")).toBe("t1"));
    act(() => navigate("/a/t1"));
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    press("Escape");
    expect(location.pathname).toBe("/");
  });

  it("gn and gp open the next and the previous artifact of the list", async () => {
    history.replaceState(null, "", "/a/t1");
    await app();
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    press("g", "n");
    expect(location.pathname).toBe("/a/t2");
    press("g", "n");
    expect(location.pathname).toBe("/a/t2");
    press("g", "p");
    expect(location.pathname).toBe("/a/t1");
  });

  it("u from a Settings section goes back to where you were", async () => {
    await app();
    press("g", "s");
    press("u");
    await waitFor(() => expect(location.pathname).toBe("/"));
  });
});

describe("an open artifact", () => {
  async function open() {
    history.replaceState(null, "", "/a/t1");
    const made = await app();
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    const by = vi.fn();
    const to = vi.fn();
    vi.stubGlobal("scrollBy", by);
    vi.stubGlobal("scrollTo", to);
    vi.spyOn(window, "innerHeight", "get").mockImplementation(() => 800);
    return { ...made, by, to };
  }

  it("j k scroll a line, ctrl D U half a page, gg G to the top and the bottom", async () => {
    const { by, to } = await open();
    press("j", "k", "ctrl d", "ctrl u");
    expect(by.mock.calls.map((c) => c[0])).toEqual([
      { top: 64, behavior: "instant" },
      { top: -64, behavior: "instant" },
      { top: 400, behavior: "instant" },
      { top: -400, behavior: "instant" },
    ]);
    press("g", "g");
    expect(to).toHaveBeenLastCalledWith({ top: 0, behavior: "instant" });
    press("G");
    expect(to).toHaveBeenLastCalledWith({ top: document.documentElement.scrollHeight, behavior: "instant" });
  });

  it("s stars it, and shift H goes to the sidebar where j k move through the rows", async () => {
    const { f, by } = await open();
    press("s");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(1));
    press("H");
    await waitFor(() => expect(focused().closest(".sidebar")).not.toBeNull());
    by.mockClear();
    press("j");
    expect(focused().getAttribute("data-row")).toBe("t2");
    expect(by).not.toHaveBeenCalled();
  });

  it("typing while / opens the hidden sidebar goes to search, without scrolling", async () => {
    const { by } = await open();
    press("L");
    expect(document.querySelector(".sidebar input")).toBeNull();
    press("/", "j", "n");
    await waitFor(() => expect(focused().matches(".sidebar input[type=search]")).toBe(true));
    expect((focused() as HTMLInputElement).value).toBe("jn");
    expect(by).not.toHaveBeenCalled();
  });

  it("/ goes to the sidebar's search; esc leaves the field and keys work again", async () => {
    const { by } = await open();
    press("/");
    await waitFor(() => expect(focused().matches(".sidebar input[type=search]")).toBe(true));
    press("j", "s", "g", "s");
    expect(by).not.toHaveBeenCalled();
    expect(location.pathname).toBe("/a/t1");
    press("Escape");
    expect(focused().matches("input")).toBe(false);
    expect(location.pathname).toBe("/a/t1");
  });
});

describe("with single-key shortcuts off", () => {
  it("letters do nothing; ctrl K finds, backspace goes back, ctrl ; opens the command bar", async () => {
    history.replaceState(null, "", "/a/t1");
    const { f } = await app();
    await screen.findByRole("heading", { level: 1, name: "Checkout redesign" });
    const by = vi.fn();
    vi.stubGlobal("scrollBy", by);
    singleKeysPref.set(false);
    press("j", "s", "g", "s", "g", "l", "u", "?", "/", ":");
    await act(async () => undefined);
    expect(by).not.toHaveBeenCalled();
    expect(location.pathname).toBe("/a/t1");
    expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(0);
    expect(screen.queryByRole("dialog")).toBeNull();
    press("ctrl ;");
    expect(await screen.findByRole("dialog", { name: "Commands" })).toBeTruthy();
    fireEvent.keyDown(focused(), { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    press("ctrl k");
    await waitFor(() => expect(focused().matches("input[type=search]")).toBe(true));
    act(() => focused().blur());
    press("Backspace");
    expect(location.pathname).toBe("/");
  });
});
