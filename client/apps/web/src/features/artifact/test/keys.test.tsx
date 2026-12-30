import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { singleKeysPref } from "../../../app/prefs.ts";
import { settle } from "../../sharing/useSettled.ts";
import { key, openArtifact, ownView, question, request, threadView } from "./setup.tsx";

afterEach(() => {
  singleKeysPref.set(true);
  vi.restoreAllMocks();
});

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  commentHeadings: () => ({ labels: [], show() {}, remove() {} }),
  renderPost: (el: HTMLElement) => {
    el.innerHTML = "<h2>Why</h2><p>Because.</p><h2>How</h2>";
    return { element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, countHeadings() {}, show() {}, destroy() {} };
  },
}));

const ok = () => ({ body: {} });
const review = () => question("q_r", { review: true, choices: undefined, text_html: "<p>Turn it on?</p>" });
const ask = () => question("q_1", { choices: ["Retry once", "Give up"], text_html: "<p>Which?</p>" });
const title = () => screen.findByRole("heading", { level: 1 });
const active = () => document.activeElement as HTMLElement;

function twoVersions() {
  const v = threadView("t1");
  const p1 = v.posts[0]!;
  return { ...v, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] };
}

describe("versions", () => {
  it("v goes to the versions, ← → home and end change the one that shows", async () => {
    openArtifact(twoVersions());
    const tabs = await screen.findByRole("tablist", { name: "Versions" });
    const tab = (n: number) => within(tabs).getByRole("tab", { name: new RegExp(`^Version ${n}\\b`) });
    // One Tab stop for the list: the chosen version.
    expect(tab(2).tabIndex).toBe(0);
    expect(tab(1).tabIndex).toBe(-1);
    key("v");
    expect(active()).toBe(tab(2));
    fireEvent.keyDown(active(), { key: "ArrowLeft" });
    expect(tab(1).getAttribute("aria-selected")).toBe("true");
    expect(active()).toBe(tab(1));
    expect(tab(1).tabIndex).toBe(0);
    fireEvent.keyDown(active(), { key: "ArrowLeft" });
    expect(active()).toBe(tab(1));
    fireEvent.keyDown(active(), { key: "End" });
    expect(active()).toBe(tab(2));
    fireEvent.keyDown(active(), { key: "Home" });
    expect(tab(1).getAttribute("aria-selected")).toBe("true");
    fireEvent.keyDown(active(), { key: "ArrowRight" });
    expect(tab(2).getAttribute("aria-selected")).toBe("true");
  });

  it("v says so when there is only one version", async () => {
    openArtifact();
    await title();
    key("v");
    expect(await screen.findByText("There is only one version")).toBeTruthy();
  });
});

describe("sections", () => {
  it("]] and J go to the next heading, [[ and K back, with focus on the stop", async () => {
    openArtifact();
    const h1 = await title();
    await screen.findByRole("heading", { level: 2, name: "Why" });
    // Laid out by hand: the header stays at the top, every other element sits 100 under the one before it.
    vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockImplementation(function (this: HTMLElement) {
      if (this.matches(".page-h, .back-bar")) return { top: 0, bottom: 48 } as DOMRect;
      const top = [...document.querySelectorAll("*")].indexOf(this) * 100 - window.scrollY;
      return { top, bottom: top + 50 } as DOMRect;
    });
    let y = 0;
    vi.spyOn(window, "scrollY", "get").mockImplementation(() => y);
    vi.spyOn(window, "innerHeight", "get").mockImplementation(() => 100_000);
    vi.stubGlobal(
      "scrollTo",
      vi.fn((to: ScrollToOptions) => {
        y = to.top ?? 0;
      }),
    );
    expect(active()).toBe(h1);
    // The stops: the title, the version's own heading, then the headings of the body.
    key("]");
    key("]");
    expect(active().textContent).toBe("Checkout redesign");
    expect(active().hasAttribute("data-keystop")).toBe(true);
    key("J");
    expect(active().textContent).toBe("Why");
    key("]");
    key("]");
    expect(active().textContent).toBe("How");
    key("J");
    expect(active().textContent).toBe("How");
    key("K");
    expect(active().textContent).toBe("Why");
    key("[");
    key("[");
    key("K");
    expect(active()).toBe(h1);
    vi.unstubAllGlobals();
  });
});

describe("copy link", () => {
  it("y copies the artifact's address and says so", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    openArtifact();
    await title();
    key("y");
    await waitFor(() => expect(writeText).toHaveBeenCalledWith(`${location.origin}/a/t1`));
    expect(await screen.findByText("Link copied")).toBeTruthy();
  });

  it("shows Copy link with its key in the ⋯ menu", async () => {
    openArtifact();
    await title();
    key(".");
    const item = within(screen.getByRole("menu", { name: "More" })).getByRole("menuitem", { name: /^Copy link/ });
    expect(item.textContent).toBe("Copy linky");
  });
});

describe("when an agent asks", () => {
  it("c asks for changes when a review is open", async () => {
    openArtifact(threadView("t1", { questions: [review()] }));
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("c");
    expect(screen.getByRole("dialog", { name: "What should change?" })).toBeTruthy();
    expect(active().tagName).toBe("TEXTAREA");
  });

  it("n says no to an agent that wants to read it", async () => {
    const { f } = openArtifact(undefined, { "POST /api/v1/access-requests/ar_1/decide": ok }, { requests: [request("ar_1")] });
    const card = await screen.findByRole("region", { name: /wants to read this/ });
    expect(within(card).getByRole("button", { name: "Don't allow" }).getAttribute("aria-keyshortcuts")).toBe("n");
    key("n");
    await waitFor(() => expect(f.of("POST", "/api/v1/access-requests/ar_1/decide")[0]?.body).toEqual({ decision: "deny" }));
  });

  it("a key held down answers one request, never the next", async () => {
    const decided = (id: string) => ({ [`POST /api/v1/access-requests/${id}/decide`]: ok });
    const { f } = openArtifact(undefined, { ...decided("ar_1"), ...decided("ar_2") }, { requests: [request("ar_1"), request("ar_2")] });
    await waitFor(() => expect(screen.getAllByRole("region", { name: /wants to read this/ })).toHaveLength(2));
    const calls = () => f.calls.filter((c) => c.url.endsWith("/decide"));
    for (const k of ["a", "n"]) fireEvent.keyDown(document.body, { key: k, repeat: true });
    await act(async () => undefined);
    expect(calls()).toHaveLength(0);
    key("n");
    await waitFor(() => expect(calls()).toHaveLength(1));
  });

  it("a second press right after an answer never answers the next request, by key or by click", async () => {
    const ms = settle.ms;
    onTestFinished(() => void (settle.ms = ms));
    settle.ms = 60_000;
    let left = [request("ar_1"), request("ar_2")];
    const decide = (id: string) => () => {
      left = left.filter((r) => r.id !== id);
      return ok();
    };
    const { f } = openArtifact(
      undefined,
      {
        "GET /api/v1/access-requests": () => ({ body: { requests: left } }),
        "POST /api/v1/access-requests/ar_1/decide": decide("ar_1"),
        "POST /api/v1/access-requests/ar_2/decide": decide("ar_2"),
      },
      { requests: left },
    );
    const cards = () => screen.queryAllByRole("region", { name: /wants to read this/ });
    await waitFor(() => expect(cards()).toHaveLength(2));
    const calls = () => f.calls.filter((c) => c.url.endsWith("/decide"));
    key("n");
    await waitFor(() => expect(cards()).toHaveLength(1));
    key("n");
    key("a");
    fireEvent.click(within(cards()[0]!).getByRole("button", { name: /^Allow/ }));
    await act(async () => undefined);
    expect(calls()).toHaveLength(1);
    settle.ms = 0;
    key("n");
    await waitFor(() => expect(calls()).toHaveLength(2));
  });

  it("a goes to the answers when there is nothing to approve", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [ask()] }));
    await screen.findByRole("radiogroup", { name: "Choices" });
    key("a");
    expect(active()).toBe(screen.getByRole("radio", { name: /Retry once/ }));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
  });

  it("r goes round the requests, one more with every press", async () => {
    openArtifact(threadView("t1", { questions: [review(), ask()] }), {}, { requests: [request("ar_1")] });
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    await screen.findByRole("region", { name: /wants to read this/ });
    const seen: (string | null | undefined)[] = [];
    for (let i = 0; i < 4; i++) {
      key("r");
      seen.push(active().closest("section")?.getAttribute("aria-label"));
    }
    expect(new Set(seen.slice(0, 3)).size).toBe(3);
    expect(seen[3]).toBe(seen[0]);
  });

  it("a number picks an answer and puts focus on it; enter there sends it", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [ask()] }), {
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
    });
    await screen.findByRole("radiogroup", { name: "Choices" });
    key("2");
    const picked = screen.getByRole("radio", { name: /Give up/ });
    expect(picked.getAttribute("aria-checked")).toBe("true");
    expect(active()).toBe(picked);
    fireEvent.keyDown(picked, { key: "Enter" });
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({ choice: "Give up" }));
    expect(await screen.findByText("Sent to Claude Code")).toBeTruthy();
  });

  it("the arrows change the answer, round and round; enter on one that isn't chosen sends nothing", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [ask()] }));
    await screen.findByRole("radiogroup", { name: "Choices" });
    key("r");
    const first = screen.getByRole("radio", { name: /Retry once/ });
    const second = screen.getByRole("radio", { name: /Give up/ });
    expect(active()).toBe(first);
    fireEvent.keyDown(first, { key: "Enter" });
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
    fireEvent.keyDown(first, { key: "ArrowDown" });
    expect(active()).toBe(second);
    expect(second.getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(second, { key: "ArrowRight" });
    expect(active()).toBe(first);
    expect(first.getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(first, { key: "ArrowUp" });
    expect(second.getAttribute("aria-checked")).toBe("true");
    fireEvent.keyDown(second, { key: "ArrowLeft" });
    expect(first.getAttribute("aria-checked")).toBe("true");
  });

  it("gives focus to the title when the card that had it is gone", async () => {
    // The answer closes the question: the next load of the artifact has no card.
    const page = openArtifact(threadView("t1", { questions: [review()] }), {
      "POST /api/v1/questions/q_r/answer": () => {
        page.update(threadView("t1"));
        return { body: { reply: "r_1" } };
      },
    });
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    const h1 = await title();
    const approve = within(card).getByRole("button", { name: /^Approve/ });
    act(() => approve.focus());
    key("a");
    await waitFor(() => expect(screen.queryByRole("region", { name: "Claude Code wants your OK" })).toBeNull());
    await waitFor(() => expect(active()).toBe(h1));
  });
});

describe("on your own artifact", () => {
  it("r renames when nothing asks, and c does nothing: there is no Comment", async () => {
    openArtifact(ownView("canvas"));
    await title();
    key("c");
    expect(screen.queryByRole("dialog")).toBeNull();
    key("r");
    expect(screen.getByRole("dialog", { name: "Rename" })).toBeTruthy();
  });
});

describe("keys that need single-key shortcuts", () => {
  it("do nothing when they are off; the versions still take the arrows", async () => {
    const writeText = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
    singleKeysPref.set(false);
    openArtifact(twoVersions());
    const tabs = await screen.findByRole("tablist", { name: "Versions" });
    const h1 = await title();
    for (const k of ["h", "v", "y", "J", "s", "S", "r", "."]) key(k);
    await act(async () => undefined);
    expect(
      within(tabs)
        .getByRole("tab", { name: /^Version 2\b/ })
        .getAttribute("aria-selected"),
    ).toBe("true");
    expect(active()).toBe(h1);
    expect(writeText).not.toHaveBeenCalled();
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.queryByRole("menu")).toBeNull();
    const tab = within(tabs).getByRole("tab", { name: /^Version 2\b/ });
    act(() => tab.focus());
    fireEvent.keyDown(tab, { key: "ArrowLeft" });
    expect(
      within(tabs)
        .getByRole("tab", { name: /^Version 1\b/ })
        .getAttribute("aria-selected"),
    ).toBe("true");
  });
});

describe("a key pressed before the server says whose the artifact is", () => {
  const long = { id: "", handle: "long", name: "Long", server: "" };
  /** Opens it; the function it returns lets that answer through. */
  async function open(view = threadView("t1"), role = "owner") {
    const held = Promise.withResolvers<void>();
    const asked = vi.fn();
    const { f } = openArtifact(view, {
      "GET /api/v1/version": () => ({ body: { features: ["share"] } }),
      "GET /api/v1/artifacts/t1/sharing": async () => {
        asked();
        await held.promise;
        return { body: { role, owner: long, people: [], links: [], copies: [] } };
      },
    });
    await title();
    await waitFor(() => expect(asked).toHaveBeenCalled());
    return { f, answered: () => act(async () => held.resolve()) };
  }

  it("c opens Comment once it does, and the key after it doesn't act on the page under it", async () => {
    const { answered } = await open();
    key("c");
    key("S");
    expect(screen.queryByRole("dialog")).toBeNull();
    await answered();
    expect(await screen.findByRole("dialog", { name: "Comment" })).toBeTruthy();
    expect(screen.getAllByRole("dialog")).toHaveLength(1);
    fireEvent.keyDown(active(), { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("a digit picks that answer", async () => {
    const { answered } = await open({ ...threadView("t1"), questions: [ask()] });
    key("2");
    await answered();
    expect((await screen.findByRole("radio", { name: /Give up/ })).getAttribute("aria-checked")).toBe("true");
  });

  it("c does nothing on somebody else's that you can only view", async () => {
    const { answered } = await open(threadView("t1"), "view");
    key("c");
    await answered();
    expect(await screen.findByRole("button", { name: /^Long's · you can/ })).toBeTruthy();
    expect(screen.queryByRole("dialog")).toBeNull();
  });

  it("a approves nothing: its card may have come after the key", async () => {
    const { f, answered } = await open({ ...threadView("t1"), questions: [review()] });
    key("a");
    await answered();
    expect(await screen.findByRole("button", { name: /Approve/ })).toBeTruthy();
    expect(f.of("POST", "/api/v1/replies")).toHaveLength(0);
  });
});
