import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { singleKeysPref } from "../../../app/prefs.ts";
import { access, key, openArtifact, ownView, question, request, threadView } from "./setup.tsx";

afterEach(() => singleKeysPref.set(true));

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  commentHeadings: () => ({ labels: [], show() {}, remove() {} }),
  renderPost: (el: HTMLElement, attachments: unknown[], opts: { followsLook?: boolean }) => {
    el.dataset.followsLook = String(opts.followsLook);
    el.textContent = `viewer with ${attachments.length} attachment(s)`;
    return { element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, countHeadings() {}, show() {}, destroy() {} };
  },
}));

const ok = () => ({ body: {} });

describe("reading an artifact", () => {
  it("has its charts and diagrams change with the theme while it is open", async () => {
    openArtifact();
    expect((await screen.findAllByText(/^viewer with/))[0]!.dataset.followsLook).toBe("true");
  });

  it("shows the path, title, meta and the latest round, and marks it read", async () => {
    const { f } = openArtifact();
    expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
    const nav = screen.getByRole("navigation", { name: "Where this is" });
    expect(nav.textContent).not.toContain("Library");
    expect(nav.textContent).toContain("vm-03");
    expect(nav.textContent).toContain("Claude Code");
    expect(screen.queryByText("Still working")).toBeNull();
    expect(screen.getByText("viewer with 1 attachment(s)")).toBeTruthy();
    await waitFor(() => expect(f.of("POST", "/api/v1/threads/t1/read")).toHaveLength(1));
    expect(screen.queryByRole("tablist", { name: "Versions" })).toBeNull();
  });

  it("restores the library's unread mark without sending a refused read again", async () => {
    const view = threadView("t1");
    view.thread.unread = true;
    let refuse!: () => void;
    const wait = new Promise<void>((resolve) => (refuse = resolve));
    const path = "/api/v1/threads/t1/read";
    let calls = 0;
    const { services, f } = openArtifact(view, {
      [`POST ${path}`]: async () => {
        await wait;
        return ++calls === 1 ? { status: 503 } : ok();
      },
      "GET /api/v1/library": () => ({
        body: { items: [{ ...view.thread, author: "agent", groups: { client: "m:m1", author: "agents" } }], as_of: 1 },
      }),
    });
    await services.library.reload();
    await waitFor(() => expect(f.of("POST", path)).toHaveLength(1));
    await act(async () => refuse());
    await waitFor(() => expect(services.library.getState().items[0]?.unread).toBe(true));
    expect(services.sync.getState().threads.t1?.thread.unread).toBe(true);
    expect(f.of("POST", path)).toHaveLength(1);
  });

  it("remembers it in Recently viewed, and its row in the library loses the new mark", async () => {
    const { services } = openArtifact(threadView("t1"), {
      "GET /api/v1/library": () => ({
        body: {
          items: [{ ...threadView("t1").thread, author: "agent", unread: true, groups: { client: "m:m1", author: "agents" } }],
          as_of: 1,
        },
      }),
    });
    await services.library.reload();
    await screen.findByRole("heading", { level: 1, name: "Thread t1" });
    await waitFor(() =>
      expect(services.recent.getState().entries[0]).toMatchObject({
        url: `${location.origin}/a/t1`,
        kind: "artifact",
        title: "Thread t1",
        where: "Home",
        source: "",
        id: "t1",
      }),
    );
    await waitFor(() => expect(services.library.getState().items[0]?.unread).toBe(false));
  });

  it("counts versions under the title like the tabs: a question between them has no number", async () => {
    const view = threadView("t1");
    const p1 = view.posts[0]!;
    const posts = [
      p1,
      { ...p1, id: "p_q", seq: 2, title: "Which?", attachments: [], question_only: true },
      { ...p1, id: "p_2", seq: 3, title: "Second" },
    ];
    openArtifact({ ...view, thread: { ...view.thread, posts: 3 }, posts });
    await screen.findByRole("tab", { name: /^Version 2/, selected: true });
    expect(document.querySelector(".cz-tempo")?.textContent).not.toMatch(/version/i);
    fireEvent.click(screen.getByRole("tab", { name: /^Version 1/ }));
    expect(document.querySelector(".cz-tempo")?.textContent).toMatch(/^version 1 of 2 · /);
  });

  it("shows the done summary on a finished thread", async () => {
    const v = threadView("t1");
    openArtifact({ ...v, thread: { ...v.thread, status: "ready", summary: "Shipped the redesign" } });
    expect(await screen.findByText("Finished: Shipped the redesign")).toBeTruthy();
  });

  it("puts focus on the title when it opens with nothing focused", async () => {
    openArtifact();
    const title = await screen.findByRole("heading", { level: 1, name: "Thread t1" });
    expect(document.activeElement).toBe(title);
  });

  it("steps through versions with h and l, and says which one shows", async () => {
    const v = threadView("t1");
    const p1 = v.posts[0]!;
    openArtifact({ ...v, thread: { ...v.thread, posts: 2 }, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] });
    const tabs = await screen.findByRole("tablist", { name: "Versions" });
    expect(within(tabs).getByRole("tab", { name: "Version 2 · Second" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("viewer with 0 attachment(s)")).toBeTruthy();
    const line = () => document.querySelector(".cz-tempo")?.textContent ?? "";
    expect(line()).not.toMatch(/version/i);
    key("h");
    expect(within(tabs).getByRole("tab", { name: "Version 1 · Checkout redesign" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Version 1 of 2")).toBeTruthy();
    expect(line()).toMatch(/^version 1 of 2 · /);
    key("h");
    expect(within(tabs).getByRole("tab", { name: "Version 1 · Checkout redesign" }).getAttribute("aria-selected")).toBe("true");
    key("l");
    expect(within(tabs).getByRole("tab", { name: "Version 2 · Second" }).getAttribute("aria-selected")).toBe("true");
    expect(screen.getByText("Version 2 of 2")).toBeTruthy();
  });

  it("numbers only work versions, and names a decision's tab by its question", async () => {
    const v = threadView("t1");
    const p1 = v.posts[0]!;
    const decision = {
      ...p1,
      id: "p_d",
      seq: 2,
      title: "Purple sign?",
      attachments: [{ index: 0, template: "decision", version: 1, data: { template: "decision", version: 1, slots: [] } }],
    };
    openArtifact({ ...v, posts: [p1, decision, { ...p1, id: "p_3", seq: 3, title: "Third", attachments: [] }] });
    const tabs = await screen.findByRole("tablist", { name: "Versions" });
    expect(
      within(tabs)
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["Version 1 · Checkout redesign", "? Purple sign?", "Version 2 · Third"]);
  });

  it("titles a version tab by the agent's summary, the post's or its template's, when its title is the artifact's own", async () => {
    const v = threadView("t1");
    const p1 = { ...v.posts[0]!, title: v.thread.title };
    openArtifact({ ...v, posts: [p1, { ...p1, id: "p_2", seq: 2, summary: "The promo field moved.\n\nMore below.", attachments: [] }] });
    const tabs = await screen.findByRole("tablist", { name: "Versions" });
    expect(
      within(tabs)
        .getAllByRole("tab")
        .map((t) => t.textContent),
    ).toEqual(["Version 1 · x", "Version 2 · The promo field moved"]);
  });

  it("keeps the chosen round's tab in view when many rounds scroll sideways, and never scrolls the page for it", async () => {
    // Laid out by hand: tabs 100 px wide in a strip that shows three.
    const place = (el: HTMLElement) => (el.role === "tab" ? Array.from(el.parentElement!.children).indexOf(el) * 100 : 0);
    vi.spyOn(HTMLElement.prototype, "offsetLeft", "get").mockImplementation(function (this: HTMLElement) {
      return place(this);
    });
    const wide = vi.spyOn(HTMLElement.prototype, "offsetWidth", "get").mockReturnValue(100);
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(300);
    const watched = new Map<Element, () => void>();
    vi.stubGlobal(
      "ResizeObserver",
      class {
        readonly run: () => void;
        constructor(run: () => void) {
          this.run = run;
        }
        observe(el: Element) {
          watched.set(el, this.run);
        }
        unobserve() {}
        disconnect() {}
      },
    );
    const page = vi.fn();
    const had = HTMLElement.prototype.scrollIntoView;
    HTMLElement.prototype.scrollIntoView = page;
    try {
      const v = threadView("t1");
      const p1 = v.posts[0]!;
      const posts = Array.from({ length: 12 }, (_, i) => ({ ...p1, id: `p_${i + 1}`, seq: i + 1, attachments: [] }));
      openArtifact({ ...v, posts });
      const strip = await screen.findByRole("tablist", { name: "Versions" });
      expect(strip.scrollLeft).toBe(900);
      wide.mockReturnValue(140); // its font arrived
      watched.get(within(strip).getAllByRole("tab")[0]!)!();
      expect(strip.scrollLeft).toBe(940);
      wide.mockReturnValue(100);
      strip.scrollLeft = 1100;
      key("h");
      expect(strip.scrollLeft).toBe(1000);
      expect(page.mock.contexts.filter((el) => (el as HTMLElement).role === "tab")).toEqual([]);
    } finally {
      HTMLElement.prototype.scrollIntoView = had;
      vi.restoreAllMocks();
      vi.unstubAllGlobals();
    }
  });

  it("shares the round on screen, not only the latest", async () => {
    const v = threadView("t1");
    const p1 = v.posts[0]!;
    const { f } = openArtifact(
      { ...v, thread: { ...v.thread, posts: 2 }, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] },
      {
        "GET /api/v1/share-hosts": () => ({
          body: {
            hosts: [
              { id: "h1", name: "Mutex", url: "https://mutex.test", agents_may_publish: true, publishes: true, copies: [], created_at: 0 },
            ],
          },
        }),
        "GET /api/v1/artifacts/t1/copies": () => ({ body: { copies: [] } }),
        "POST /api/v1/artifacts/t1/copies": () => ({
          body: {
            id: "sc1",
            artifact_id: "t1",
            title: "Thread t1",
            audience: "public",
            host: "Mutex",
            link: "https://mutex.test/p/x",
            version: 1,
            behind: 0,
            sync: "manual",
            state: "public",
            created_at: 0,
            updated_at: 0,
          },
        }),
      },
    );
    await screen.findByRole("tablist", { name: "Versions" });
    key("h");
    key("S");
    const dialog = await screen.findByRole("dialog", { name: /^Share/ });
    expect(await within(dialog).findByText("Version 1 of 2")).toBeTruthy();
    fireEvent.click(await within(dialog).findByRole("button", { name: "Publish on Mutex" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/copies")[0]?.body).toEqual({ host_id: "h1", sync: false, version: 1 }));
  });

  it("says a missing artifact is not found", async () => {
    openArtifact(undefined, {
      "GET /api/v1/threads/t1": () => ({ status: 404, body: { error: { kind: "not_found", message: "no such artifact" } } }),
    });
    expect(await screen.findByText("No longer available")).toBeTruthy();
    expect(screen.getByRole("link", { name: "Back to the library" })).toBeTruthy();
  });

  it("shows who can read it when that isn't the level", async () => {
    openArtifact(undefined, {}, { access: access({ rule: "owner" }) });
    expect(await screen.findByRole("button", { name: "Readable by Only you" })).toBeTruthy();
  });

  it("says of your own artifact that follows the level what its library row says", async () => {
    openArtifact(ownView("canvas"), {}, { access: access({ rule: "follow" }) });
    expect(await screen.findByRole("button", { name: "Readable by Only you" })).toBeTruthy();
    expect(screen.queryByText(/your default/)).toBeNull();
  });

  it("says when the artifact on screen is deleted elsewhere, and shows it again once that is undone", async () => {
    let gone = false;
    const { services } = openArtifact(undefined, {
      "GET /api/v1/threads/t1": () =>
        gone ? { status: 404, body: { error: { kind: "not_found", message: "no such artifact" } } } : { body: threadView("t1") },
    });
    expect(await screen.findByText(/Promo field/)).toBeTruthy();
    gone = true;
    await act(() => services.sync.refreshThread("t1").catch(() => undefined));
    expect(screen.queryByText(/Promo field/)).toBeNull();
    expect(await screen.findByText("No longer available")).toBeTruthy();
    gone = false;
    await act(() => services.sync.refreshThread("t1").then(() => undefined));
    expect(await screen.findByText(/Promo field/)).toBeTruthy();
  });

  it("shows a retryable error when access fails to load", async () => {
    let fail = true;
    openArtifact(undefined, {
      "GET /api/v1/artifacts/t1/access": () =>
        fail
          ? { status: 500, body: { error: { kind: "internal", message: "access down" } } }
          : { body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 } },
    });
    expect(await screen.findByText("Access down.")).toBeTruthy();
    fail = false;
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await waitFor(() => expect(screen.queryByText("Access down.")).toBeNull());
  });
});

describe("questions", () => {
  it("answers with a key and a note, then Undo takes the answer back", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [question("q_1")] }), {
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_9" } }),
      "POST /api/v1/replies/r_9/take-back": ok,
    });
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    expect(within(card).getByText("Retry or quarantine?")).toBeTruthy();
    const send = within(card).getByRole("button", { name: "Send" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    expect(within(card).queryByRole("textbox", { name: "Add a note (optional)" })).toBeNull();
    key("2");
    expect(
      within(card)
        .getByRole("radio", { name: /Quarantine both/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
    fireEvent.change(within(card).getByRole("textbox", { name: "Add a note (optional)" }), { target: { value: "until Monday" } });
    expect(Object.values({ ...localStorage }).some((v) => String(v).includes("until Monday"))).toBe(true);
    fireEvent.click(send);
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({ choice: "Quarantine both", text: "until Monday" }),
    );
    fireEvent.click(await screen.findByRole("button", { name: "Undo" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_9/take-back")).toHaveLength(1));
  });

  it("keeps the picked choice when it is clicked again, and asks before leaving while the answer is on its way", async () => {
    let release: (v: { body: unknown }) => void = () => undefined;
    openArtifact(threadView("t1", { questions: [question("q_1")] }), {
      "POST /api/v1/questions/q_1/answer": () => new Promise((r) => (release = r)),
    });
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    const pick = within(card).getByRole("radio", { name: /Retry once/ });
    fireEvent.click(pick);
    fireEvent.click(pick);
    expect(pick.getAttribute("aria-checked")).toBe("true");
    const leave = () => {
      const e = new Event("beforeunload", { cancelable: true });
      window.dispatchEvent(e);
      return e.defaultPrevented;
    };
    expect(leave()).toBe(false);
    fireEvent.click(within(card).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(leave()).toBe(true));
    await act(async () => release({ body: { reply: "r_1" } }));
    await waitFor(() => expect(leave()).toBe(false));
  });

  it("stars it from the ⋯ menu, with Undo", async () => {
    const { f } = openArtifact(undefined, { "POST /api/v1/artifacts/t1/star": ok, "DELETE /api/v1/artifacts/t1/star": ok });
    await screen.findByRole("heading", { level: 1, name: "Thread t1" });
    fireEvent.click(screen.getByRole("button", { name: "More" }));
    fireEvent.click(within(screen.getByRole("menu")).getByRole("menuitem", { name: /^Star/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t1/star")).toHaveLength(1));
    expect(await screen.findByText("Starred")).toBeTruthy();
  });

  it("r puts you in the question, a number picks a choice", async () => {
    openArtifact(threadView("t1", { questions: [question("q_1", { choices: ["Retry once", "Give up"] })] }));
    await screen.findByRole("radiogroup", { name: "Choices" });
    key("r");
    expect(document.activeElement).toBe(screen.getByRole("radio", { name: /Retry once/ }));
    key("2");
    expect(screen.getByRole("radio", { name: /Give up/ }).getAttribute("aria-checked")).toBe("true");
  });

  it("does not send an answer on Ctrl Enter during composition", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [question("q_1", { choices: [] })] }), {
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_9" } }),
    });
    const box = await screen.findByRole("textbox", { name: "Your answer" });
    fireEvent.change(box, { target: { value: "yes" } });
    await act(async () => void fireEvent.keyDown(box, { key: "Enter", ctrlKey: true, isComposing: true }));
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
  });

  it("ctrl Z undoes the last action while its message shows", async () => {
    const { f } = openArtifact(threadView("t1", { questions: [question("q_1", { choices: [] })] }), {
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_9" } }),
      "POST /api/v1/replies/r_9/take-back": ok,
    });
    const box = await screen.findByRole("textbox", { name: "Your answer" });
    fireEvent.change(box, { target: { value: "yes" } });
    fireEvent.keyDown(box, { key: "Enter", ctrlKey: true });
    await screen.findByText("Sent to Claude Code");
    key("z", { ctrlKey: true });
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_9/take-back")).toHaveLength(1));
  });

  it("shows your answer, whether the agent has it, and takes it back", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered" })],
      replies: [
        { id: "r_1", kind: "answer", thread: "t1", question: "q_1", choice: "Retry once", delivered: false, created_at: Date.now() },
      ],
    });
    const { f } = openArtifact(view, { "POST /api/v1/replies/r_1/take-back": ok });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    expect(card.textContent).toContain("You answered Retry once");
    expect(card.textContent).toContain("Not picked up yet");
    fireEvent.click(within(card).getByRole("button", { name: "Change" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_1/take-back")).toHaveLength(1));
    expect(await screen.findByText("Taken back. Nothing was sent")).toBeTruthy();
  });

  it("opens the whole text of an answered question that is cut off", async () => {
    // jsdom lays nothing out: two lines of 40 px, unless the card shows it all.
    const heights = [
      vi.spyOn(Element.prototype, "scrollHeight", "get").mockReturnValue(90),
      vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockImplementation(function (this: HTMLElement) {
        return this.closest(".whole") ? 90 : 40;
      }),
    ];
    openArtifact(
      threadView("t1", {
        questions: [question("q_1", { status: "answered", text_html: "<p>Ship it?</p><p><strong>If no:</strong> I wait</p>" })],
        replies: [
          { id: "r_1", kind: "answer", thread: "t1", question: "q_1", choice: "Retry once", delivered: true, created_at: Date.now() },
        ],
      }),
    );
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    const all = within(card).getByRole("button", { name: "Show all", expanded: false });
    fireEvent.click(all);
    expect(card.classList).toContain("whole");
    fireEvent.click(within(card).getByRole("button", { name: "Show less", expanded: true }));
    expect(card.classList).not.toContain("whole");
    for (const h of heights) h.mockRestore();
  });

  it("answers again once the agent has the answer, as a correction, with the keys", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered" })],
      replies: [
        { id: "r_1", kind: "answer", thread: "t1", question: "q_1", choice: "Retry once", delivered: true, created_at: Date.now() },
      ],
    });
    const { f } = openArtifact(view, { "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_2" } }) });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    expect(within(card).queryByRole("button", { name: "Change" })).toBeNull();
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    expect(card.textContent).toContain("Claude Code already has your answer. A new one goes as a correction.");
    expect(document.activeElement).toBe(within(card).getByRole("radio", { name: /Retry once/ }));
    key("2");
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({ choice: "Quarantine both", again: true }));
    expect(await screen.findByText("Correction sent to Claude Code")).toBeTruthy();
  });

  it("says a waiting correction is one, and that taking it back leaves the earlier answer", async () => {
    const at = Date.now();
    const sent = { kind: "answer", thread: "t1", question: "q_1" };
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered" })],
      replies: [
        { ...sent, id: "r_1", choice: "Retry once", delivered: true, created_at: at },
        { ...sent, id: "r_2", choice: "Quarantine both", correction: true, delivered: false, created_at: at },
      ],
    });
    openArtifact(view, { "POST /api/v1/replies/r_2/take-back": ok });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    expect(card.textContent).toContain("You answered Quarantine both");
    expect(card.textContent).toContain("Correction · Not picked up yet");
    fireEvent.click(within(card).getByRole("button", { name: "Change" }));
    expect(await screen.findByText("Taken back. Claude Code keeps your earlier answer")).toBeTruthy();
  });

  it("says a correction can't reach a session that has ended, before you type one", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered" })],
      replies: [
        {
          id: "r_1",
          kind: "answer",
          thread: "t1",
          question: "q_1",
          choice: "Retry once",
          delivered: true,
          session_ended: true,
          created_at: Date.now(),
        },
      ],
    });
    openArtifact(view);
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    expect(card.textContent).toContain("Claude Code has it");
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    expect(within(card).getByRole("status").textContent).toContain(
      "session has ended, so it can't get a new answer. Add a comment instead.",
    );
    expect(within(card).queryByRole("radio")).toBeNull();
    fireEvent.click(within(card).getByRole("button", { name: "Cancel" }));
    expect(within(card).queryByRole("status")).toBeNull();
  });

  it("says when the session of a waiting correction has ended, and still takes it back", async () => {
    const at = Date.now();
    const sent = { kind: "answer", thread: "t1", question: "q_1", session_ended: true, created_at: at };
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered" })],
      replies: [
        { ...sent, id: "r_1", choice: "Retry once", delivered: true },
        { ...sent, id: "r_2", choice: "Quarantine both", correction: true, delivered: false },
      ],
    });
    const { f } = openArtifact(view, { "POST /api/v1/replies/r_2/take-back": ok });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    expect(card.textContent).toContain("Correction · Not picked up: the agent's session has ended");
    expect(card.textContent).not.toContain("Not picked up yet");
    fireEvent.click(within(card).getByRole("button", { name: "Change" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/replies/r_2/take-back")).toHaveLength(1));
  });

  it("reads an open artifact again when a session is revoked or its CLI removed elsewhere, so a waiting correction says so", async () => {
    const at = Date.now();
    const sent = { kind: "answer", thread: "t1", question: "q_1", created_at: at };
    const waiting = (ended: boolean) =>
      threadView("t1", {
        questions: [question("q_1", { status: "answered" })],
        replies: [
          { ...sent, id: "r_1", choice: "Retry once", delivered: true, session_ended: ended },
          { ...sent, id: "r_2", choice: "Quarantine both", correction: true, delivered: false, session_ended: ended },
        ],
      });
    let events: object[] = [];
    const { services, update } = openArtifact(waiting(false), {
      "GET /api/v1/events": () => ({ body: { events, last: 1 + events.length } }),
      "GET /api/v1/threads": () => ({ body: { threads: [] } }),
    });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    await act(() => services.sync.start());
    await waitFor(() => expect(services.sync.getState().connection).toBe("polling"));
    expect(card.textContent).toContain("Correction · Not picked up yet");
    update(waiting(true));
    events = [{ seq: 2, kind: "machine.changed", ref: "m_1", at }];
    act(() => services.sync.reconnect());
    await waitFor(() => expect(card.textContent).toContain("Correction · Not picked up: the agent's session has ended"));
    services.sync.stop();
  });

  it("keeps what you wrote when the server refuses the correction, and says why", async () => {
    const view = threadView("t1", {
      questions: [question("q_1", { status: "answered", choices: [] })],
      replies: [{ id: "r_1", kind: "answer", thread: "t1", question: "q_1", text: "Yes", delivered: true, created_at: Date.now() }],
    });
    openArtifact(view, {
      "POST /api/v1/questions/q_1/answer": () => ({
        status: 409,
        body: { error: { kind: "conflict", message: "the agent session has ended", fix: "add a comment to the artifact instead" } },
      }),
    });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    const box = within(card).getByRole("textbox") as HTMLTextAreaElement;
    fireEvent.change(box, { target: { value: "No" } });
    fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
    expect((await within(card).findByRole("alert")).textContent?.toLowerCase()).toContain("add a comment");
    expect(box.value).toBe("No");
  });
});

describe("reviews", () => {
  const review = () =>
    threadView("t1", { questions: [question("q_r", { review: true, choices: undefined, text_html: "<p>Turn it on?</p>" })] });

  it("approves with a", async () => {
    const { f } = openArtifact(review(), { "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }) });
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("a");
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({ verdict: "approve", post_id: "p_1" }));
    expect(await screen.findByText("Approved. Sent to Claude Code")).toBeTruthy();
  });

  it("asks what should change", async () => {
    const { f } = openArtifact(review(), { "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }) });
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
    const dialog = screen.getByRole("dialog", { name: "What should change?" });
    const send = within(dialog).getByRole("button", { name: "Send" }) as HTMLButtonElement;
    expect(send.disabled).toBe(true);
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Keep the old copy" } });
    fireEvent.click(send);
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({
        verdict: "request_changes",
        text: "Keep the old copy",
        post_id: "p_1",
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("points the change at a part of the document", async () => {
    const view = review();
    const data = {
      template: "x",
      title: "",
      slots: [{ name: "sum", label: "Summary", block: "text", value: { md: "a", html: "<p>a</p>" } }],
    };
    const posts = [{ ...view.posts[0]!, attachments: [{ index: 0, template: "x", data }] }];
    const { f, services, update } = openArtifact(
      { ...view, posts },
      {
        "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }),
        "GET /api/v1/version": () => ({ body: { server: "0.3.2" } }),
      },
    );
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("c");
    const dialog = screen.getByRole("dialog", { name: "What should change?" });
    const part = within(dialog).getByRole("button", { name: "Summary" });
    fireEvent.click(part);
    expect(part.getAttribute("aria-pressed")).toBe("true");
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Say Promo code" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    const spot = { attachment: 0, block: "sum" };
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({
        verdict: "request_changes",
        text: "Say Promo code",
        post_id: "p_1",
        spot,
      }),
    );
    update({
      ...view,
      posts,
      questions: [{ ...view.questions[0]!, status: "answered" }],
      replies: [
        {
          id: "r_1",
          kind: "answer",
          thread: "t1",
          question: "q_r",
          post: "p_1",
          verdict: "request_changes",
          text: "Say Promo code",
          spot,
          delivered: false,
          created_at: Date.now(),
        },
      ],
    });
    await act(async () => {
      await services.sync.refreshThread("t1");
    });
    expect((await screen.findByRole("region", { name: /^Your answer/ })).textContent).toContain("You asked for changes on Summary");
    // Once on the page: at its pin in the document, not in the card too.
    expect(screen.getAllByText(/Say Promo code/)).toHaveLength(1);
    expect(screen.getByLabelText("Pin 1")).toBeTruthy();
  });

  it("corrects a verdict the agent has, only on the latest version", async () => {
    const view = review();
    const p1 = view.posts[0]!;
    const answered = {
      ...view,
      questions: [{ ...view.questions[0]!, status: "answered" }],
      replies: [
        {
          id: "r_1",
          kind: "answer",
          thread: "t1",
          question: "q_r",
          post: "p_1",
          verdict: "approve",
          delivered: true,
          created_at: Date.now(),
        },
      ],
    };
    const { f, services, update } = openArtifact(answered, { "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_2" } }) });
    const card = await screen.findByRole("region", { name: /^Your answer/ });
    fireEvent.click(within(card).getByRole("button", { name: "Answer again" }));
    fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
    const dialog = screen.getByRole("dialog", { name: "What should change?" });
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Not yet" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({
        verdict: "request_changes",
        text: "Not yet",
        post_id: "p_1",
        again: true,
      }),
    );
    update({ ...answered, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] });
    await act(async () => {
      await services.sync.refreshThread("t1");
    });
    await waitFor(() => expect(screen.queryByRole("button", { name: "Answer again" })).toBeNull());
  });

  it("sends the viewed post id when the review question has none", async () => {
    const view = threadView("t1", {
      questions: [question("q_r", { review: true, choices: undefined, text_html: "<p>Turn it on?</p>", post_id: undefined })],
    });
    const { f } = openArtifact(view, { "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }) });
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    key("a");
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({ verdict: "approve", post_id: "p_1" }));
  });

  it("disables sending a change request when a newer round arrives", async () => {
    const base = review();
    const p1 = base.posts[0]!;
    const next = { ...base, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] };
    const { f, services, update } = openArtifact(base);
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
    const dialog = screen.getByRole("dialog", { name: "What should change?" });
    const box = within(dialog).getByRole("textbox");
    fireEvent.change(box, { target: { value: "Keep the old copy" } });
    update(next);
    await act(async () => {
      await services.sync.refreshThread("t1");
    });
    // Version 1 stays on screen while its dialog is open; the words stay in it.
    expect(within(dialog).getByRole("status").textContent).toContain("A new version arrived");
    expect((box as HTMLTextAreaElement).value).toBe("Keep the old copy");
    expect((within(dialog).getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true);
    fireEvent.keyDown(box, { key: "Escape" });
    const kept = await screen.findByRole("region", { name: /^Not sent/ });
    expect((within(kept).getByRole("textbox") as HTMLTextAreaElement).value).toBe("Keep the old copy");
    fireEvent.click(within(kept).getByRole("button", { name: "Discard" }));
    // Nothing is written on it any more: the page follows the latest version again.
    expect(await screen.findByText(/A review waits on version 1/)).toBeTruthy();
    expect(screen.queryByRole("region", { name: "Claude Code wants your OK" })).toBeNull();
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
  });

  it("disables verdicts and allows dismissing a review for an older round", async () => {
    const base = review();
    const p1 = base.posts[0]!;
    const view = { ...base, posts: [p1, { ...p1, id: "p_2", seq: 2, title: "Second", attachments: [] }] };
    const { f } = openArtifact(view, { "POST /api/v1/questions/q_r/dismiss": ok });
    fireEvent.click(await screen.findByRole("button", { name: "Show" }));
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    expect(within(card).getByRole("status").textContent).toContain("A new version arrived");
    expect((within(card).getByRole("button", { name: "Approve" }) as HTMLButtonElement).disabled).toBe(true);
    expect((within(card).getByRole("button", { name: "Ask for changes" }) as HTMLButtonElement).disabled).toBe(true);
    key("a");
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
    fireEvent.click(within(card).getByRole("button", { name: "Dismiss" }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_r/dismiss")).toHaveLength(1));
  });

  it("keeps what you wrote when asking for changes fails, and sends it on retry", async () => {
    let attempts = 0;
    const { f } = openArtifact(review(), {
      "POST /api/v1/questions/q_r/answer": () => {
        attempts += 1;
        return attempts === 1 ? { status: 500, body: { error: { kind: "internal", message: "boom" } } } : { body: { reply: "r_1" } };
      },
    });
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
    const dialog = screen.getByRole("dialog", { name: "What should change?" });
    fireEvent.change(within(dialog).getByRole("textbox"), { target: { value: "Keep the old copy" } });
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    expect(await within(dialog).findByText("Boom.")).toBeTruthy();
    expect(screen.getByRole("dialog", { name: "What should change?" })).toBeTruthy();
    expect((within(dialog).getByRole("textbox") as HTMLTextAreaElement).value).toBe("Keep the old copy");
    fireEvent.click(within(dialog).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(2);
  });
});

describe("words not sent yet", () => {
  const box = () => screen.getByRole("textbox", { name: "What should change?" }) as HTMLTextAreaElement;

  it("asking for changes still has the text and the part after Esc, until it is sent", async () => {
    const view = threadView("t1", { questions: [question("q_r", { review: true, choices: undefined, text_html: "<p>OK?</p>" })] });
    const post = view.posts[0]!;
    const file = { name: "plan.pdf", sha256: "s", size: 1, type: "application/pdf" };
    const withFile = { ...view, posts: [{ ...post, attachments: [{ index: 0, file }] }] };
    openArtifact(withFile, { "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }) });
    const card = await screen.findByRole("region", { name: "Claude Code wants your OK" });
    const open = () => fireEvent.click(within(card).getByRole("button", { name: "Ask for changes" }));
    open();
    fireEvent.click(screen.getByRole("button", { name: "plan.pdf" }));
    fireEvent.change(box(), { target: { value: "Shorter" } });
    fireEvent.keyDown(box(), { key: "Escape" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    open();
    expect(box().value).toBe("Shorter");
    expect(screen.getByRole("button", { name: "plan.pdf" }).getAttribute("aria-pressed")).toBe("true");
    fireEvent.click(within(screen.getByRole("dialog")).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(Object.keys(localStorage).filter((k) => k.endsWith(".changes"))).toEqual([]);
  });
});

describe("single-key shortcuts", () => {
  it("do nothing on the artifact when single-key shortcuts are off", async () => {
    singleKeysPref.set(false);
    const { f } = openArtifact(
      threadView("t1", {
        questions: [
          question("q_r", { review: true, choices: undefined, text_html: "<p>Turn it on?</p>" }),
          question("q_1", { choices: ["Retry once", "Give up"], text_html: "<p>Which?</p>" }),
        ],
      }),
      {
        "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }),
        "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_2" } }),
        "POST /api/v1/access-requests/ar_1/decide": ok,
      },
      { requests: [request("ar_1")] },
    );
    await screen.findByRole("region", { name: "Claude Code wants your OK" });
    await screen.findByRole("region", { name: "Codex · 3f2a wants to read this" });
    key("a");
    key("c");
    key("1");
    key("y");
    await act(async () => undefined);
    expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(0);
    expect(f.of("POST", "/api/v1/access-requests/ar_1/decide")).toHaveLength(0);
    expect(screen.queryByRole("dialog")).toBeNull();
    expect(screen.getByRole("radio", { name: /Retry once/ }).getAttribute("aria-checked")).toBe("false");

    singleKeysPref.set(true);
    key("a");
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(1));
  });
});

describe("back online", () => {
  it("loads the artifact again by itself when the browser comes back online", async () => {
    let offline = true;
    const { f } = openArtifact(threadView("t1"), {
      "GET /api/v1/artifacts/t1/access": () => {
        if (offline) throw new Error("offline");
        return { body: { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 } };
      },
    });
    expect(await screen.findByText(/Can't reach the Cadenza server/)).toBeTruthy();
    const before = f.of("GET", "/api/v1/threads/t1").length;
    offline = false;
    act(() => void window.dispatchEvent(new Event("online")));
    await waitFor(() => expect(screen.queryByText(/Can't reach the Cadenza server/)).toBeNull());
    expect(f.of("GET", "/api/v1/threads/t1").length).toBeGreaterThan(before);
  });

  it("Try again really fetches again, and a first load that failed opens once it works", async () => {
    let offline = true;
    const view = threadView("t1");
    const { f } = openArtifact(view, {
      "GET /api/v1/threads/t1": () => {
        if (offline) throw new Error("offline");
        return { body: view };
      },
    });
    const retry = await screen.findByRole("button", { name: "Try again" });
    offline = false;
    fireEvent.click(retry);
    expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
    expect(f.of("GET", "/api/v1/threads/t1").length).toBeGreaterThanOrEqual(2);
  });

  it("opens by itself once the server answers again", async () => {
    let down = true;
    const view = threadView("t1");
    const answer = (body: unknown) => () => {
      if (down) throw new Error("down");
      return { body };
    };
    const { services } = openArtifact(view, {
      "GET /api/v1/threads/t1": answer(view),
      "GET /api/v1/events": answer({ events: [], last: 1 }),
      "GET /api/v1/threads": answer({ threads: [] }),
    });
    services.sync.start();
    await screen.findByRole("button", { name: "Try again" });
    await waitFor(() => expect(services.sync.getState().connection).toBe("offline"));
    down = false;
    services.sync.stop();
    services.sync.start();
    expect(await screen.findByRole("heading", { level: 1, name: "Thread t1" })).toBeTruthy();
    services.sync.stop();
  });
});

it("reads the artifact language on text and templates", async () => {
  const view = threadView("t1");
  view.posts[0]!.lang = "vi";
  openArtifact(view);
  expect((await screen.findByText(/Promo field/)).closest("[lang]")?.getAttribute("lang")).toBe("vi");
  expect(
    screen
      .getByText(/^viewer with/)
      .closest("[lang]")
      ?.getAttribute("lang"),
  ).toBe("vi");
});
