// Answers and comments that wait, and sending them together.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { SyncState } from "@cadenza/app-transport";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { forgetWords } from "../../../app/unsentWords.ts";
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
    fireEvent.click(within(await screen.findByRole("region", { name: "Waiting to be sent" })).getByRole("button", { name: "Take out" }));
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
    expect(await screen.findByRole("alert")).toBeTruthy();
    fireEvent.click(button("Send all"));
    await waitFor(() => expect(f.of("POST", SEND)).toHaveLength(2));
    const [a, b] = f.of("POST", SEND).map((c) => c.body);
    expect(b).toEqual(a);
  });

  it.each([
    ["an outage goes", 0, 0],
    ["a refusal stays", 409, 1],
  ])("once the connection is back, the red line of %s", async (_, status, left) => {
    const { services } = openArtifact(view([ask(1), ask(2)]), {
      ...version,
      [`POST ${SEND}`]: () => {
        if (!status) throw new TypeError("Failed to fetch");
        return { status, body: { error: { kind: "conflict", message: "Not now" } } };
      },
    });
    await queueOne();
    fireEvent.click(button("Send all"));
    expect(await screen.findByRole("alert")).toBeTruthy();
    const turns = (connection: SyncState["connection"]) => act(() => services.sync["set"]({ connection }));
    turns("offline");
    expect(screen.getAllByRole("alert").length).toBeGreaterThan(0);
    turns("live");
    expect(screen.queryAllByRole("alert")).toHaveLength(left);
    expect(kept("q_1").queued).toBe("1");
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
    expect(await screen.findByText("Too much for one send. Take out 1 comment first")).toBeTruthy();
    fireEvent.click(button(/^Approve/));
    expect((await screen.findByRole("alert")).textContent).toContain("Take out 1 comment first");
    expect(f.of("POST", SEND)).toHaveLength(0);
  });

  it("sends them with Ask for changes, which then needs no words of its own", async () => {
    const { f } = openArtifact(view([review]), { ...version, ...sent() });
    await comment("Shorter title");
    fireEvent.click(button(/^Ask for changes/));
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
    fireEvent.click(await screen.findByRole("button", { name: "Take out: A shorter title" }));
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
