// Answers and comments that wait, and sending them together.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { questionWords } from "@cadenza/app-state";
import { describe, expect, it, onTestFinished } from "vitest";
import { forgetWords } from "../../../app/unsentWords.ts";
import { answeredBeforePref } from "../cards/QueueHint.tsx";
import { settle } from "../../sharing/useSettled.ts";
import { key, openArtifact, question, threadView } from "./setup.tsx";

const SEND = "/api/v1/threads/t1/answers";
const ask = (n: number, extra: Partial<QuestionView> = {}) => question(`q_${n}`, { n, text_html: `<p>Question ${n}?</p>`, ...extra });
const view = (questions: QuestionView[], extra: Partial<ThreadView> = {}) => threadView("t1", { questions, ...extra });
const version = { "GET /api/v1/version": () => ({ body: { features: ["questions"] } }) };
const sent = (open = 0) => ({ [`POST ${SEND}`]: () => ({ body: { send_id: "s", replies: [{ reply: "r_1" }], open, replayed: false } }) });

const kept = (id: string) => JSON.parse(localStorage.getItem(`cadenza.unsent/home/answer/${id}`) ?? "{}") as Record<string, string>;
const button = (name: string | RegExp) => screen.getByRole("button", { name });
const bar = () => screen.findByRole("group", { name: "Questions" });

/** Picks an answer for the question on screen and puts it in the queue. */
async function queueOne(choice = /Retry once/) {
  fireEvent.click(await screen.findByRole("radio", { name: choice }));
  fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
}

const goOn = async () => fireEvent.click(within(await bar()).getByRole("button", { name: "Next open question" }));

async function openList() {
  fireEvent.click(within(await bar()).getAllByRole("button", { name: /left|waiting/ })[0]!);
  return screen.findByRole("dialog", { name: "Questions" });
}

describe("what Add to queue and Skip do", () => {
  const line = "Add to queue saves your answer to send later. Skip tells the agent you won't answer.";

  it("is said under the first question, and no more once you used one", async () => {
    answeredBeforePref.set(false);
    openArtifact(view([ask(1), ask(2)]), version);
    expect(await screen.findByText(line)).toBeTruthy();
    await queueOne();
    await goOn();
    expect(screen.getByText("Question 2?")).toBeTruthy();
    expect(screen.queryByText(line)).toBeNull();
    answeredBeforePref.set(false);
  });

  it("keeps the first card in place when another question is answered", async () => {
    answeredBeforePref.set(false);
    onTestFinished(() => answeredBeforePref.set(false));
    openArtifact(view([ask(1), ask(2)]), version);
    const hint = await screen.findByText(line);
    await act(async () => answeredBeforePref.set(true));
    expect(screen.queryByText(line)).toBe(hint);
    cleanup();
    openArtifact(view([ask(3)]), version);
    await screen.findByText("Question 3?");
    expect(screen.queryByText(line)).toBeNull();
  });

  it("is said no more once you skipped one", async () => {
    answeredBeforePref.set(false);
    openArtifact(view([ask(1), ask(2)]), { ...version, "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }) });
    expect(await screen.findByText(line)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Skip" }));
    await waitFor(() => expect(screen.queryByText(line)).toBeNull());
    answeredBeforePref.set(false);
  });
});

describe("the queue", () => {
  it("sends nothing until Send all, then everything in one call", async () => {
    const { f } = openArtifact(view([ask(1), ask(2), ask(3)]), { ...version, ...sent(1) });
    await queueOne();
    expect(kept("q_1")).toMatchObject({ choice: "Retry once", queued: "1" });
    await goOn();
    expect(screen.getByText("Question 2?")).toBeTruthy();
    fireEvent.click(screen.getByRole("radio", { name: /Quarantine both/ }));
    fireEvent.change(screen.getByRole("textbox"), { target: { value: "until Monday" } });
    key("q");
    expect((await bar()).textContent).toContain("2 waiting");
    expect(f.calls.filter((c) => c.method === "POST" && /answer/.test(c.url))).toHaveLength(0);
    fireEvent.click(button("Send all"));
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(1));
    expect(f.of("POST", SEND)[0]?.body).toEqual({
      send_id: expect.stringMatching(/^[A-Za-z0-9_-]{8,64}$/) as string,
      answers: [
        { question_id: "q_1", choice: "Retry once" },
        { question_id: "q_2", choice: "Quarantine both", text: "until Monday" },
      ],
    });
    expect(await screen.findByText("Sent to Claude Code · 1 still open")).toBeTruthy();
    expect(kept("q_1")).toEqual({});
  });

  it("changes an answer that waits, or takes it out", async () => {
    openArtifact(view([ask(1)]), version);
    await queueOne();
    const card = await screen.findByRole("region", { name: "Waiting to be sent" });
    expect(card.textContent).toContain("Retry once");
    fireEvent.click(within(card).getByRole("button", { name: "Change" }));
    expect((await screen.findByRole("radio", { name: /Retry once/ })).getAttribute("aria-checked")).toBe("true");
    expect(kept("q_1").queued).toBeUndefined();
    fireEvent.click(button("Add to queue"));
    fireEvent.click(within(await screen.findByRole("region", { name: "Waiting to be sent" })).getByRole("button", { name: "Remove" }));
    expect((await screen.findByRole("radio", { name: /Retry once/ })).getAttribute("aria-checked")).toBe("false");
    expect(kept("q_1")).toEqual({});
  });

  it("keeps the queue over a reload, and drops it when the person signs out", async () => {
    localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ choice: "Retry once", queued: "1" }));
    openArtifact(view([ask(1), ask(2)]), version);
    expect((await bar()).textContent).toContain("1 waiting");
    act(() => forgetWords());
    expect(localStorage.getItem("cadenza.unsent/home/answer/q_1")).toBeNull();
  });

  it("shows what another tab put in the queue", async () => {
    openArtifact(view([ask(1), ask(2)]), version);
    await bar();
    localStorage.setItem("cadenza.unsent/home/answer/q_2", JSON.stringify({ choice: "Retry once", queued: "1" }));
    act(() => void window.dispatchEvent(new StorageEvent("storage", { key: "cadenza.unsent/home/answer/q_2" })));
    expect((await bar()).textContent).toContain("1 waiting");
  });

  it("sends the same press again with the same id when the connection dropped", async () => {
    let n = 0;
    const { f } = openArtifact(view([ask(1), ask(2)]), {
      ...version,
      [`POST ${SEND}`]: () =>
        ++n === 1
          ? { status: 502, body: { error: { kind: "internal", message: "no answer" } } }
          : { body: { send_id: "s", replies: [{ reply: "r_1", question_id: "q_1" }], open: 1, replayed: true } },
    });
    await queueOne();
    fireEvent.click(button("Send all"));
    expect(await screen.findByText(questionWords.notSent)).toBeTruthy();
    fireEvent.click(button("Send all"));
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(2));
    const [a, b] = f.of("POST", SEND).map((c) => c.body);
    expect(b).toEqual(a);
  });

  it.each([
    ["an outage goes", 0, 0],
    ["a refusal stays", 409, 1],
  ])("once the connection is back, the line of %s", async (_, status, left) => {
    let down = true;
    const { services } = openArtifact(view([ask(1), ask(2)]), {
      ...version,
      "GET /api/v1/events": () => {
        if (down) throw new TypeError("Failed to fetch");
        return { body: { events: [], last: 1 } };
      },
      [`POST ${SEND}`]: () => {
        if (!status) throw new TypeError("Failed to fetch");
        return { status, body: { error: { kind: "conflict", message: "Not now" } } };
      },
    });
    await queueOne();
    fireEvent.click(button("Send all"));
    const line = status ? "Not now." : questionWords.noConnection;
    expect(await screen.findByText(line)).toBeTruthy();
    onTestFinished(() => services.sync.stop());
    await act(() => services.sync.start());
    await waitFor(() => expect(services.sync.getState().connection).toBe("offline"));
    expect(screen.getAllByText(line)).toHaveLength(1);
    down = false;
    services.sync.stop();
    await act(() => services.sync.start());
    await waitFor(() => expect(services.sync.getState().connection).toBe("polling"));
    expect(screen.queryAllByText(line)).toHaveLength(left);
    expect(kept("q_1").queued).toBe("1");
  });

  it("says that your answers are kept when the server fails, not its status number", async () => {
    openArtifact(view([ask(1), ask(2)]), { ...version, [`POST ${SEND}`]: () => ({ status: 500, body: "" }) });
    await queueOne();
    fireEvent.click(button("Send all"));
    expect((await screen.findByRole("alert")).textContent).toBe(questionWords.notSent);
  });

  it("keeps your words as Not sent when a question was closed meanwhile, and the rest still waits", async () => {
    const made = openArtifact(view([ask(1), ask(2), ask(3)]), {
      ...version,
      [`POST ${SEND}`]: () => ({ status: 409, body: { error: { kind: "conflict", message: "question q_1 is already dismissed" } } }),
    });
    await queueOne();
    await goOn();
    await queueOne();
    made.update(view([ask(1, { status: "dismissed" }), ask(2), ask(3)]));
    fireEvent.click(button("Send all"));
    const lost = await screen.findByText(/This question was closed before your answer arrived/);
    expect(lost.closest("section")?.textContent).toContain("Retry once");
    expect((await bar()).textContent).toContain("1 waiting");
  });
});

describe("Skip", () => {
  it("goes at once, and a skipped question can be answered after all", async () => {
    const reply = { id: "r_1", post: "p_1", question: "q_1", kind: "answer", skipped: true, delivered: false, created_at: Date.now() };
    const made = openArtifact(view([ask(1), ask(2)]), {
      ...version,
      "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
      "POST /api/v1/replies/r_1/take-back": () => ({ body: {} }),
    });
    fireEvent.click(await screen.findByRole("button", { name: "Skip" }));
    await waitFor(() => expect(made.f.of("POST", "/api/v1/questions/q_1/answer")[0]?.body).toEqual({ skip: true }));
    made.update(view([ask(1, { status: "answered" }), ask(2)], { replies: [reply] as unknown as ThreadView["replies"] }));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
    fireEvent.click(await screen.findByRole("button", { name: "Answer after all" }));
    await waitFor(() => expect(made.f.of("POST", "/api/v1/replies/r_1/take-back")).toHaveLength(1));
  });
});

describe("the list", () => {
  it("uses the recommended answer for the rest, not for what you wrote or what has none", async () => {
    localStorage.setItem("cadenza.unsent/home/answer/q_2", JSON.stringify({ note: "mine" }));
    openArtifact(view([ask(1, { recommend: "Retry once" }), ask(2, { recommend: "Retry once" }), ask(3)]), version);
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", { name: "Use recommended for the rest (1)" }));
    expect(kept("q_1")).toMatchObject({ choice: "Retry once", queued: "1" });
    expect(kept("q_2")).toEqual({ note: "mine" });
    expect(kept("q_3")).toEqual({});
    expect(within(list).queryByRole("button", { name: /Use recommended/ })).toBeNull();
    expect(within(list).getByRole("button", { name: "Send all" })).toBeTruthy();
  });

  it("shows only the open ones when asked, under the agent's groups, and goes to one", async () => {
    openArtifact(view([ask(1, { status: "answered" }), ask(2, { group: "Naming" }), ask(3, { group: "Naming" })]), version);
    const list = await openList();
    expect(within(list).getByText("Question 1?")).toBeTruthy();
    fireEvent.click(within(list).getByRole("radio", { name: "Open" }));
    expect(within(list).queryByText("Question 1?")).toBeNull();
    expect(within(list).getAllByRole("heading", { name: "Naming" })).toHaveLength(1);
    fireEvent.click(within(list).getByRole("button", { name: /Question 3/ }));
    expect(screen.queryByRole("dialog")).toBeNull();
    expect((await bar()).textContent).toContain("3 of 3");
  });
});

describe("Approve open proposals", () => {
  const propose = (n: number, extra: Partial<QuestionView> = {}) =>
    ask(n, { choices: undefined, proposal_html: `<p>Plan ${n}</p>`, ...extra });
  const approve = (n: number) => ({ name: `Approve open proposals (${n})` });
  const holdFor = (ms: number) => {
    const before = settle.ms;
    settle.ms = ms;
    onTestFinished(() => void (settle.ms = before));
  };

  it("puts them in the queue and sends nothing until Send all", async () => {
    holdFor(0);
    localStorage.setItem("cadenza.unsent/home/answer/q_3", JSON.stringify({ decision: "reject", queued: "1" }));
    const { f } = openArtifact(view([propose(1), propose(2), propose(3), ask(4, { recommend: "Retry once" })]), { ...version, ...sent(1) });
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    expect(within(list).queryByRole("button", { name: /Approve open/ })).toBeNull();
    expect(document.activeElement?.textContent).toContain("2 approved, not sent yet");
    expect(within(list).getByRole("button", { name: "Remove: Question 1? · Plan 1" })).toBeTruthy();
    expect(f.calls.filter((c) => c.method === "POST" && /answer/.test(c.url))).toHaveLength(0);
    expect(kept("q_4")).toEqual({});
    const send = within(list).getByRole("button", { name: "Send all" });
    await waitFor(() => expect(send.hasAttribute("disabled")).toBe(false));
    fireEvent.click(send);
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(1));
    expect(f.of("POST", SEND)[0]?.body).toMatchObject({
      answers: [
        { question_id: "q_1", decision: "approve" },
        { question_id: "q_2", decision: "approve" },
        { question_id: "q_3", decision: "reject" },
      ],
    });
  });

  it("can be undone, and keeps the focus in the dialog", async () => {
    openArtifact(view([propose(1), propose(2)]), version);
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    fireEvent.click(within(list).getByRole("button", { name: "Undo" }));
    expect([kept("q_1"), kept("q_2")]).toEqual([{}, {}]);
    expect(within(list).getByRole("button", approve(2))).toBeTruthy();
    expect(list.contains(document.activeElement)).toBe(true);
  });

  it("holds Send all back for a moment, so a double click sends nothing", async () => {
    holdFor(60_000);
    const { f } = openArtifact(view([propose(1), propose(2)]), { ...version, ...sent() });
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    fireEvent.click(within(list).getByRole("button", { name: "Send all" }));
    await act(async () => {});
    expect(f.of("POST", SEND)).toHaveLength(0);
  });

  it("leaves out a proposal the agent takes back, before or after the press", async () => {
    const made = openArtifact(view([propose(1), propose(2), propose(3), propose(4)]), version);
    const list = await openList();
    await within(list).findByRole("button", approve(4));
    const now = async (gone: number[]) => {
      made.update(view([1, 2, 3, 4].map((n) => propose(n, gone.includes(n) ? { status: "withdrawn" } : {}))));
      await act(async () => void (await made.services.sync.refreshThread("t1")));
    };
    await now([1]);
    fireEvent.click(await within(list).findByRole("button", approve(3)));
    expect(kept("q_1")).toEqual({});
    await now([1, 2]);
    expect(await within(list).findByText(/2 approved, not sent yet/)).toBeTruthy();
    expect(within(list).queryByRole("button", { name: "Remove: Question 2? · Plan 2" })).toBeNull();
  });

  it("holds Send all back again when you approve once more right after Undo", async () => {
    holdFor(20);
    const { f } = openArtifact(view([propose(1), propose(2)]), { ...version, ...sent() });
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    await waitFor(() => expect(within(list).getByRole("button", { name: "Send all" }).hasAttribute("disabled")).toBe(false));
    settle.ms = 60_000;
    fireEvent.click(within(list).getByRole("button", { name: "Undo" }));
    fireEvent.click(within(list).getByRole("button", approve(2)));
    // Not there when Approve is held back too.
    const send = within(list).queryByRole("button", { name: "Send all" });
    if (send) fireEvent.click(send);
    await act(async () => {});
    expect(f.of("POST", SEND)).toHaveLength(0);
  });

  it("keeps the focus on what it did when pressed again for proposals that came later", async () => {
    holdFor(0);
    const made = openArtifact(view([propose(1), propose(2)]), version);
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    made.update(view([1, 2, 3, 4].map((n) => propose(n))));
    await act(async () => void (await made.services.sync.refreshThread("t1")));
    const again = await within(list).findByRole("button", approve(2));
    await waitFor(() => expect(again.hasAttribute("disabled")).toBe(false));
    again.focus();
    fireEvent.click(again);
    // Not the page: its text has the line too.
    expect(list.contains(document.activeElement)).toBe(true);
    expect(document.activeElement?.textContent).toContain("4 approved, not sent yet");
  });

  it("keeps the focus in the dialog after Use recommended, and holds the other buttons back for a moment", async () => {
    holdFor(60_000);
    const { f } = openArtifact(view([propose(1), propose(2), ask(3, { recommend: "Retry once" })]), { ...version, ...sent() });
    const list = await openList();
    const use = await within(list).findByRole("button", { name: /Use recommended/ });
    use.focus();
    fireEvent.click(use);
    expect(kept("q_3")).toMatchObject({ choice: "Retry once", queued: "1" });
    expect(list.contains(document.activeElement)).toBe(true);
    fireEvent.click(within(list).getByRole("button", approve(2)));
    fireEvent.click(within(list).getByRole("button", { name: "Send all" }));
    await act(async () => {});
    expect([kept("q_1"), kept("q_2")]).toEqual([{}, {}]);
    expect(f.of("POST", SEND)).toHaveLength(0);
  });

  it("doesn't press Use recommended with the second click of a double click", async () => {
    holdFor(60_000);
    openArtifact(view([propose(1), propose(2), ask(3, { recommend: "Retry once" })]), version);
    const list = await openList();
    fireEvent.click(await within(list).findByRole("button", approve(2)));
    fireEvent.click(within(list).getByRole("button", { name: /Use recommended/ }));
    expect(kept("q_1")).toMatchObject({ decision: "approve" });
    expect(kept("q_3")).toEqual({});
  });

  it("stays out of a Send all you pressed before it, also while that waits for another tab", async () => {
    holdFor(0);
    localStorage.setItem("cadenza.unsent/home/answer/q_3", JSON.stringify({ decision: "reject", queued: "1" }));
    let start = () => {};
    const turn = new Promise<void>((done) => (start = done));
    const before = Object.getOwnPropertyDescriptor(navigator, "locks");
    Object.defineProperty(navigator, "locks", {
      configurable: true,
      value: { request: (_: string, run: () => Promise<unknown>) => turn.then(run) },
    });
    onTestFinished(() => {
      if (before) Object.defineProperty(navigator, "locks", before);
      else Reflect.deleteProperty(navigator, "locks");
    });
    const { f } = openArtifact(view([propose(1), propose(2), propose(3)]), { ...version, ...sent(2) });
    const list = await openList();
    await within(list).findByRole("button", approve(2));
    fireEvent.click(within(list).getByRole("button", { name: "Send all" }));
    expect(within(list).getByRole("button", { name: "Sending…" })).toBeTruthy();
    fireEvent.click(within(list).getByRole("button", approve(2)));
    await act(async () => start());
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(1));
    expect((f.of("POST", SEND)[0]?.body as { answers: unknown }).answers).toEqual([{ question_id: "q_3", decision: "reject" }]);
    expect([kept("q_1"), kept("q_2")]).toMatchObject([
      { decision: "approve", queued: "1" },
      { decision: "approve", queued: "1" },
    ]);
  });

  it("isn't offered for one open proposal, nor on a server without a queue", async () => {
    openArtifact(view([propose(1), propose(2, { status: "withdrawn" }), ask(3, { recommend: "Retry once" })]), version);
    const list = await openList();
    await within(list).findByRole("button", { name: /Use recommended/ });
    expect(within(list).queryByRole("button", { name: /Approve open/ })).toBeNull();
    cleanup();
    const { f } = openArtifact(view([propose(1), propose(2)]), { "GET /api/v1/version": () => ({ body: { features: [] } }) });
    await openList();
    await waitFor(() => expect(f.of("GET", "/api/v1/version").length).toBeGreaterThan(0));
    await act(async () => {});
    expect(screen.queryByRole("button", { name: /Approve open/ })).toBeNull();
  });
});

it("sets a question without a group apart from the group before it", async () => {
  openArtifact(view([ask(1, { group: "Naming" }), ask(2)]), version);
  const row = within(await openList()).getByRole("button", { name: /Question 2/ });
  expect(row.closest("li")?.className).toBe("cz-qlist-apart");
});

describe("a review", () => {
  const review = question("q_r", { review: true, choices: undefined, text_html: "<p>Good to ship?</p>" });
  const comment = async (text: string) => {
    fireEvent.click(await screen.findByRole("button", { name: "Add a comment" }));
    const box = await screen.findByRole("dialog", { name: "Add a comment" });
    fireEvent.change(within(box).getByRole("textbox"), { target: { value: text } });
    fireEvent.click(within(box).getByRole("button", { name: "Add to queue" }));
  };

  it("collects comments and sends them with Approve", async () => {
    const { f } = openArtifact(view([review]), { ...version, ...sent() });
    await comment("Shorter title");
    await comment("Drop the last line");
    expect(await screen.findByText("Sends 2 comments")).toBeTruthy();
    expect(f.of("POST", SEND)).toHaveLength(0);
    fireEvent.click(button(/^Approve/));
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(1));
    expect(f.of("POST", SEND)[0]?.body).toMatchObject({
      comments: [
        { post_id: "p_1", kind: "note", text: "Shorter title", send_id: expect.any(String) },
        { post_id: "p_1", kind: "note", text: "Drop the last line", send_id: expect.any(String) },
      ],
      review: { question_id: "q_r", verdict: "approve", post_id: "p_1" },
    });
  });

  it("says before you press when there are too many, and sends none of them", async () => {
    const list = Array.from({ length: 101 }, (_, i) => ({ id: `c${i}`, text: `Comment ${i}` }));
    localStorage.setItem("cadenza.unsent/home/answer/p_1.comments", JSON.stringify({ list: JSON.stringify(list) }));
    const { f } = openArtifact(view([review]), { ...version, ...sent() });
    expect(await screen.findByText("Too much to send at once. Remove 1 comment first")).toBeTruthy();
    fireEvent.click(button(/^Approve/));
    expect((await screen.findByRole("alert")).textContent).toContain("Remove 1 comment first");
    expect(f.of("POST", SEND)).toHaveLength(0);
  });

  it("sends them with Request changes, which then needs no words of its own", async () => {
    const { f } = openArtifact(view([review]), { ...version, ...sent() });
    await comment("Shorter title");
    fireEvent.click(button(/^Request changes/));
    const box = await screen.findByRole("dialog", { name: "What should change?" });
    fireEvent.click(within(box).getByRole("button", { name: "Send" }));
    await waitFor(() => expect(f.of("POST", SEND)[0]?.body).toMatchObject({ review: { verdict: "request_changes" } }));
  });

  it("changes a comment that waits, or takes it out", async () => {
    openArtifact(view([review]), version);
    await comment("Shorter title");
    fireEvent.click(await screen.findByRole("button", { name: "Change: Shorter title" }));
    const box = await screen.findByRole("dialog");
    fireEvent.change(within(box).getByRole("textbox"), { target: { value: "A shorter title" } });
    fireEvent.click(within(box).getByRole("button", { name: "Add to queue" }));
    fireEvent.click(await screen.findByRole("button", { name: "Remove: A shorter title" }));
    expect(screen.queryByText("A shorter title")).toBeNull();
    expect(kept("p_1.comments")).toEqual({});
  });

  it("approves as before when nothing waits", async () => {
    const { f } = openArtifact(view([review]), { ...version, "POST /api/v1/questions/q_r/answer": () => ({ body: { reply: "r_1" } }) });
    fireEvent.click(await screen.findByRole("button", { name: /^Approve/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/questions/q_r/answer")[0]?.body).toEqual({ verdict: "approve", post_id: "p_1" }));
  });
});

it("offers no queue, Skip or collected comments on a server that doesn't know them", async () => {
  const review = question("q_r", { review: true, choices: undefined, text_html: "<p>Good to ship?</p>" });
  const { f } = openArtifact(view([ask(1), ask(2), review]), { "GET /api/v1/version": () => ({ body: { features: [] } }) });
  await bar();
  await waitFor(() => expect(f.of("GET", "/api/v1/version").length).toBeGreaterThan(0));
  await act(async () => {});
  for (const name of ["Add to queue", "Skip", "Add a comment"]) expect(screen.queryByRole("button", { name })).toBeNull();
  expect(screen.getByRole("button", { name: "Send" })).toBeTruthy();
});
