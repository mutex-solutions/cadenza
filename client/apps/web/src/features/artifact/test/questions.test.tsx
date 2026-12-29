// Questions that come together: the bar, their places, one at a time, and the keys. queue.test.tsx has the sending.
import { act, fireEvent, renderHook, screen, waitFor, within } from "@testing-library/react";
import type { Asked } from "@cadenza/app-state";
import type { PostView, QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { describe, expect, it, vi } from "vitest";
import { useInView } from "../questions/useInView.ts";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const slot = (name: string) => ({ name, block: "text", label: name, value: { md: name, html: `<p>${name} text</p>` } });
const plan = { template: "plan", version: 1, slots: [slot("goal"), slot("risks")] };
const post: PostView = {
  ...threadView("t1").posts[0]!,
  attachments: [{ index: 0, template: "plan", version: 1, data: plan }] as PostView["attachments"],
};
const ask = (n: number, extra: Partial<QuestionView> = {}) => question(`q_${n}`, { n, text_html: `<p>Question ${n}?</p>`, ...extra });
const view = (questions: QuestionView[], extra: Partial<ThreadView> = {}) => threadView("t1", { posts: [post], questions, ...extra });
const withQueue = { "GET /api/v1/version": () => ({ body: { features: ["questions"] } }) };

const bar = () => screen.findByRole("group", { name: "Questions" });
const asking = () => screen.getAllByRole("region", { name: /^Claude Code asks/ });
const holder = (text: string) => screen.getByText(text).closest(".cz-place");
const after = (text: string) => holder(text)?.previousElementSibling?.getAttribute("data-slot");

/** Puts each question so far down the window, in a long page that is scrolled in the middle. */
function laidOut(tops: Record<string, number>) {
  let now = tops;
  const real = Element.prototype.getBoundingClientRect;
  const boxes = vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function (this: Element) {
    const top = now[(this as HTMLElement).dataset?.question ?? ""];
    return top === undefined ? real.call(this) : new DOMRect(100, top, 400, 200);
  });
  const tall = vi.spyOn(document.documentElement, "scrollHeight", "get").mockReturnValue(9000);
  return {
    moved: (next: typeof tops) => void (now = next),
    scrolled: (next: typeof tops) => {
      now = next;
      fireEvent.scroll(window);
    },
    restore: () => {
      boxes.mockRestore();
      tall.mockRestore();
    },
  };
}

describe("the bar", () => {
  it("says where you are and what is left, and its arrows go round the open ones", async () => {
    openArtifact(view([ask(1), ask(2, { status: "answered" }), ask(3)]));
    const top = await bar();
    expect(top.textContent).toContain("1 of 3 · 2 left");
    fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
    expect(top.textContent).toContain("3 of 3 · 2 left");
    expect(screen.getByText("Question 3?")).toBeTruthy();
    expect(document.activeElement?.closest("[data-question]")?.getAttribute("data-question")).toBe("q_3");
    fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
    expect(top.textContent).toContain("1 of 3");
    fireEvent.click(within(top).getByRole("button", { name: "Previous open question" }));
    expect(top.textContent).toContain("3 of 3");
  });

  it("goes to a card whose name says the question and its number", async () => {
    openArtifact(view([ask(1), ask(2, { status: "withdrawn" }), ask(3)]));
    fireEvent.click(within(await bar()).getByRole("button", { name: "Next open question" }));
    expect(document.activeElement).toBe(screen.getByRole("region", { name: "Claude Code asks: Question 3? 2 of 2" }));
  });

  it("isn't there for one question about the whole version, as before", async () => {
    openArtifact(view([ask(1)]));
    await screen.findByText("Question 1?");
    expect(screen.getByRole("region", { name: "Claude Code asks: Question 1?" })).toBeTruthy();
    expect(screen.queryByRole("group", { name: "Questions" })).toBeNull();
  });

  it("says All answered when the last one is, then goes", async () => {
    const made = openArtifact(view([ask(1), ask(2, { status: "answered" })]));
    await bar();
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      made.update(view([ask(1, { status: "answered" }), ask(2, { status: "answered" })]));
      await act(async () => void (await made.services.sync.refreshThread("t1")));
      expect(await screen.findByText("All answered")).toBeTruthy();
      act(() => void vi.advanceTimersByTime(4100));
      expect(screen.queryByText("All answered")).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it("goes to the first question also when that is on screen already", async () => {
    const page = laidOut({ q_1: 200, q_2: 1500 });
    const at = () => document.activeElement?.closest("[data-question]")?.getAttribute("data-question");
    try {
      openArtifact(view([ask(1, { at: { attachment: 0, block: "goal" } }), ask(2, { at: { attachment: 0, block: "risks" } })]));
      const top = await bar();
      await waitFor(() => expect(top.textContent).toContain("1 of 2"));
      fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
      expect(at()).toBe("q_1");
      fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
      expect(at()).toBe("q_2");
    } finally {
      page.restore();
    }
  });

  it("doesn't pass the question that moved up when you skipped the one before", async () => {
    const page = laidOut({ q_1: 200, q_2: 700, q_3: 2800 });
    const block = (name: string) => ({ at: { attachment: 0, block: name } });
    const three = (first: Partial<QuestionView> = {}) => view([ask(1, first), ask(2, block("goal")), ask(3, block("risks"))]);
    try {
      const made = openArtifact(three(), {
        ...withQueue,
        "POST /api/v1/questions/q_1/answer": () => {
          made.update(three({ status: "answered" }));
          return { body: { reply: "rp_1", session: "s", queued: false } };
        },
      });
      const top = await bar();
      await screen.findByText("Question 3?");
      const skip = await within(screen.getByText("Question 1?").closest("[data-question]") as HTMLElement).findByRole("button", {
        name: "Skip",
      });
      skip.focus();
      fireEvent.click(skip);
      await waitFor(() => expect(top.textContent).toContain("2 left"));
      page.scrolled({ q_1: -400, q_2: 150, q_3: 2200 });
      await waitFor(() => expect(top.textContent).toContain("2 of 3"));
      fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
      expect(document.activeElement?.closest("[data-question]")?.getAttribute("data-question")).toBe("q_2");
    } finally {
      page.restore();
    }
  });

  it("goes to the first question when that is further down", async () => {
    openArtifact(view([ask(1, { at: { attachment: 0, block: "goal" } }), ask(2, { at: { attachment: 0, block: "risks" } })]));
    const top = await bar();
    await waitFor(() => expect(top.textContent).toBe("‹2 left›"));
    fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
    expect(top.textContent).toContain("1 of 2");
  });

  it("names the question on screen while you scroll, and its arrows go on from there", async () => {
    const page = laidOut({ q_1: 200, q_2: 1500, q_3: 2800 });
    try {
      const block = (name: string) => ({ at: { attachment: 0, block: name } });
      openArtifact(view([ask(1), ask(2, block("goal")), ask(3, block("risks"))]));
      const top = await bar();
      await screen.findByText("Question 3?");
      expect(top.textContent).toContain("1 of 3");
      const focus = document.activeElement;
      page.scrolled({ q_1: -1100, q_2: 200, q_3: 1500 });
      await waitFor(() => expect(top.textContent).toContain("2 of 3"));
      page.scrolled({ q_1: -2400, q_2: -1100, q_3: 200 });
      await waitFor(() => expect(top.textContent).toContain("3 of 3"));
      // Scrolling changes no card and moves no focus.
      expect(screen.getByText("Question 1?")).toBeTruthy();
      expect(document.activeElement).toBe(focus);
      fireEvent.click(within(top).getByRole("button", { name: "Previous open question" }));
      expect(top.textContent).toContain("2 of 3");
    } finally {
      page.restore();
    }
  });

  it("goes on when the question you went to is taken back and you scroll", async () => {
    const page = laidOut({ q_1: 200, q_2: 1500, q_3: 2800 });
    const three = (second: Partial<QuestionView> = {}) =>
      view([ask(1), ask(2, { at: { attachment: 0, block: "goal" }, ...second }), ask(3, { at: { attachment: 0, block: "risks" } })]);
    try {
      const made = openArtifact(three());
      const top = await bar();
      await screen.findByText("Question 3?");
      page.scrolled({ q_1: -1100, q_2: 200, q_3: 1500 });
      fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
      await waitFor(() => expect(top.textContent).toContain("2 of 3"));
      made.update(three({ status: "withdrawn" }));
      await act(async () => void (await made.services.sync.refreshThread("t1")));
      await waitFor(() => expect(top.textContent).toBe("‹2 left›"));
      fireEvent.wheel(window);
      page.scrolled({ q_1: -2400, q_2: -1100, q_3: 200 });
      await waitFor(() => expect(top.textContent).toContain("2 of 2"));
    } finally {
      page.restore();
    }
  });

  it("names no question that isn't in the version any more", () => {
    const asked = (id: string): Asked[] => [{ q: ask(1, { id }), state: "open", n: 1 }] as unknown as Asked[];
    const { result, rerender } = renderHook(({ list }) => useInView(list, undefined), { initialProps: { list: asked("q_1") } });
    act(() => result.current.goTo("q_1"));
    expect(result.current.named).toBe("q_1");
    rerender({ list: asked("q_2") });
    expect(result.current.named).toBeUndefined();
  });

  it("names the question on screen also when a part opened and nobody scrolled", async () => {
    let resized = () => {};
    vi.stubGlobal(
      "ResizeObserver",
      class {
        constructor(tell: () => void) {
          resized = tell;
        }
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    const page = laidOut({ q_1: 200, q_2: 1500 });
    const cards = ["q_1", "q_2"].map((id) => Object.assign(document.createElement("div"), { id }));
    for (const card of cards) card.dataset.question = card.id;
    document.body.append(...cards);
    try {
      const list = [1, 2].map((n) => ({ q: ask(n), state: "open", n })) as unknown as Asked[];
      const { result } = renderHook(() => useInView(list, undefined));
      await waitFor(() => expect(result.current.named).toBe("q_1"));
      page.moved({ q_1: -1100, q_2: 200 });
      resized();
      await waitFor(() => expect(result.current.named).toBe("q_2"));
    } finally {
      for (const card of cards) card.remove();
      page.restore();
      vi.unstubAllGlobals();
    }
  });

  it("doesn't listen to scrolling in an artifact without questions", () => {
    const added = vi.spyOn(window, "addEventListener");
    const scrolls = () => added.mock.calls.filter(([event]) => event === "scroll").length;
    try {
      const { rerender } = renderHook(({ asked }) => useInView(asked, undefined), { initialProps: { asked: [] as Asked[] } });
      expect(scrolls()).toBe(0);
      rerender({ asked: [{ q: ask(1), state: "open" }] as Asked[] });
      expect(scrolls()).toBe(1);
    } finally {
      added.mockRestore();
    }
  });

  it("moves with ] q and [ q", async () => {
    openArtifact(view([ask(1), ask(2)]));
    const top = await bar();
    key("]");
    key("q");
    expect(top.textContent).toContain("2 of 2");
    key("[");
    key("q");
    expect(top.textContent).toContain("1 of 2");
  });
});

describe("where questions show", () => {
  it("puts a question after its part, and one about the whole version at the top", async () => {
    openArtifact(view([ask(1), ask(2, { at: { attachment: 0, block: "goal" } }), ask(3, { at: { attachment: 0, block: "risks" } })]));
    await bar();
    await waitFor(() => expect(after("Question 2?")).toBe("goal"));
    expect(after("Question 3?")).toBe("risks");
    expect(holder("Question 1?")).toBeNull();
    expect(screen.getByText("Question 1?").closest("#requests")).toBeTruthy();
  });

  it("puts a question at the top when its part isn't in the version", async () => {
    openArtifact(view([ask(1, { at: { attachment: 0, block: "gone" } }), ask(2)]));
    await bar();
    expect(screen.getByText("Question 1?").closest("#requests")).toBeTruthy();
  });

  it("shows one question of a place at a time, also with 60 of them", async () => {
    openArtifact(view(Array.from({ length: 60 }, (_, i) => ask(i + 1))));
    expect((await bar()).textContent).toContain("1 of 60 · 60 left");
    expect(asking()).toHaveLength(1);
  });

  it("answers the one you are at with the number keys, wherever it is", async () => {
    openArtifact(view([ask(1), ask(2, { at: { attachment: 0, block: "goal" } })]));
    const top = await bar();
    await waitFor(() => expect(after("Question 2?")).toBe("goal"));
    fireEvent.click(within(top).getByRole("button", { name: "Next open question" }));
    key("2");
    const card = screen.getByText("Question 2?").closest("section")!;
    expect(
      within(card)
        .getByRole("radio", { name: /Quarantine both/ })
        .getAttribute("aria-checked"),
    ).toBe("true");
  });

  it("folds many answered ones to a line that opens the list", async () => {
    openArtifact(view([1, 2, 3, 4, 5].map((n) => ask(n, { status: "answered" })).concat(ask(6, { status: "withdrawn" }), ask(7))));
    expect((await screen.findByText(/5 answered · 1 withdrawn/)).textContent).toContain("Show");
    fireEvent.click(screen.getByRole("button", { name: "Show" }));
    const list = await screen.findByRole("dialog", { name: "Questions" });
    expect(within(list).getByText("Question 4?")).toBeTruthy();
  });
});

describe("what a card says", () => {
  it("marks the recommended answer with its reason, and never picks it for you", async () => {
    openArtifact(view([ask(1, { recommend: "Retry once", reason: "It passed locally." })]));
    const choice = await screen.findByRole("radio", { name: /Retry once/ });
    expect(choice.textContent).toContain("Recommended · It passed locally.");
    expect(choice.getAttribute("aria-checked")).toBe("false");
    expect((screen.getByRole("button", { name: "Send" }) as HTMLButtonElement).disabled).toBe(true);
  });

  it("shows a question its agent took back, with nothing to answer", async () => {
    openArtifact(view([ask(1, { status: "withdrawn", closed_at: Date.now() - 60_000 })]));
    const card = await screen.findByRole("region", { name: "Withdrawn" });
    expect(card.textContent).toContain("Claude Code took this question back");
    expect(within(card).queryByRole("button")).toBeNull();
  });

  it("sends a decision on a proposal, and a change only with its new wording", async () => {
    const { f } = openArtifact(
      view([ask(1, { choices: undefined, ask_html: "<p>Use this title?</p>", proposal_html: "<p>Ship it</p>" })]),
      {
        ...withQueue,
        "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
      },
    );
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    expect(card.textContent).toContain("Ship it");
    const send = within(card).getByRole("button", { name: "Send" }) as HTMLButtonElement;
    fireEvent.click(within(card).getByRole("radio", { name: "Change" }));
    expect(send.disabled).toBe(true);
    fireEvent.change(within(card).getByRole("textbox", { name: "The new wording" }), { target: { value: "Ship it today" } });
    fireEvent.change(within(card).getByRole("textbox", { name: "Add a reason…" }), { target: { value: "Says when" } });
    fireEvent.click(send);
    await waitFor(() =>
      expect(f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({
        decision: "change",
        text: "Ship it today",
        note: "Says when",
      }),
    );
  });

  it("picks a decision with a, and never approves the version's review by mistake once it is answered", async () => {
    const proposal = ask(1, { choices: undefined, ask_html: "<p>Use this title?</p>", proposal_html: "<p>Ship it</p>" });
    const review = question("q_r", { review: true, choices: undefined, text_html: "<p>Good to ship?</p>" });
    const made = openArtifact(view([proposal, review]), withQueue);
    const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
    act(() => within(card).getByRole("radio", { name: "Approve" }).focus());
    const press = () => act(() => void fireEvent.keyDown(document.activeElement!, { key: "a" }));
    press();
    expect(within(card).getByRole("radio", { name: "Approve" }).getAttribute("aria-checked")).toBe("true");
    const said = { id: "r_1", post: "p_1", question: "q_1", kind: "answer", decision: "approve", delivered: false, created_at: Date.now() };
    made.update(view([{ ...proposal, status: "answered" }, review], { replies: [said] as unknown as ThreadView["replies"] }));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
    expect(document.activeElement?.closest("section")?.getAttribute("aria-label")).toBe("Your answer");
    press();
    await act(async () => {});
    expect(made.f.of("POST", "/api/v1/questions/q_r/answer")).toHaveLength(0);
  });
});

it("names the version questions still wait on, and goes there", async () => {
  const p2 = { ...post, id: "p_2", seq: 2, title: "Second", attachments: [] };
  openArtifact(view([ask(1), ask(2)], { posts: [post, p2] }));
  expect(await screen.findByText(/2 questions are still waiting on version 1/)).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Show" }));
  expect(await screen.findByText("Question 1?")).toBeTruthy();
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
