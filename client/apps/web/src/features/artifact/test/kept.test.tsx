// What must not get lost or go twice while you answer: words, proposals, comments. Found by using the app.
import { act, cleanup, fireEvent, screen, waitFor, within } from "@testing-library/react";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { openArtifact, question, threadView } from "./setup.tsx";

const SEND = "/api/v1/threads/t1/answers";
const ask = (n: number, extra: Partial<QuestionView> = {}) => question(`q_${n}`, { n, text_html: `<p>Question ${n}?</p>`, ...extra });
const view = (questions: QuestionView[], replies: object[] = []) =>
  threadView("t1", { questions, replies: replies as unknown as ThreadView["replies"] });
const version = { "GET /api/v1/version": () => ({ body: { features: ["questions"] } }) };
const reply = (extra: object) => ({
  id: "r_1",
  post: "p_1",
  question: "q_1",
  kind: "answer",
  delivered: false,
  created_at: Date.now(),
  ...extra,
});

it("still has the words you wrote when you take a Skip back", async () => {
  const made = openArtifact(view([ask(1, { choices: undefined }), ask(2)]), {
    ...version,
    "POST /api/v1/questions/q_1/answer": () => ({ body: { reply: "r_1" } }),
    "POST /api/v1/replies/r_1/take-back": () => ({ body: {} }),
  });
  const skip = await screen.findByRole("button", { name: "Skip" });
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "Half an answer" } });
  fireEvent.click(skip);
  await waitFor(() => expect(made.f.of("POST", "/api/v1/questions/q_1/answer")).toHaveLength(1));
  made.update(view([ask(1, { choices: undefined, status: "answered" }), ask(2)], [reply({ skipped: true })]));
  await act(async () => void (await made.services.sync.refreshThread("t1")));
  fireEvent.click(await screen.findByRole("button", { name: "Answer after all" }));
  await waitFor(() => expect(made.f.of("POST", "/api/v1/replies/r_1/take-back")).toHaveLength(1));
  made.update(view([ask(1, { choices: undefined }), ask(2)]));
  await act(async () => void (await made.services.sync.refreshThread("t1")));
  await screen.findByRole("button", { name: "Skip" });
  expect(screen.getByRole<HTMLTextAreaElement>("textbox").value).toBe("Half an answer");
});

describe("a proposal keeps showing what was proposed", () => {
  const proposal = { choices: undefined, ask_html: "<p>Name of the setting</p>", proposal_html: "<p>Call it Keep up to date</p>" };

  it("while your answer waits", async () => {
    localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ decision: "approve", queued: "1" }));
    openArtifact(view([ask(1, proposal)]), version);
    const card = await screen.findByRole("region", { name: "Waiting to be sent" });
    expect(card.textContent).toContain("Call it Keep up to date");
  });

  it("once you answered", async () => {
    openArtifact(view([ask(1, { ...proposal, status: "answered" })], [reply({ decision: "approve" })]), version);
    const said = await screen.findByText("You approved");
    expect(said.closest("section")?.textContent).toContain("Call it Keep up to date");
  });

  it("once it is withdrawn", async () => {
    openArtifact(view([ask(1, { ...proposal, status: "withdrawn", closed_at: Date.now() })]), version);
    const card = await screen.findByRole("region", { name: "Withdrawn" });
    expect(card.textContent).toContain("Call it Keep up to date");
  });
});

it("shows no error any more once a send whose answer got lost turns out to have arrived", async () => {
  const made = openArtifact(view([ask(1), ask(2)]), {
    ...version,
    [`POST ${SEND}`]: () => ({ status: 502, body: { error: { kind: "internal", message: "no answer" } } }),
  });
  fireEvent.click(await screen.findByRole("radio", { name: /Retry once/ }));
  fireEvent.click(await screen.findByRole("button", { name: "Add to queue" }));
  fireEvent.click(screen.getByRole("button", { name: "Send all" }));
  await screen.findByRole("alert");
  const send_id = (made.f.of("POST", SEND)[0]?.body as { send_id: string }).send_id;
  made.update(view([ask(1, { status: "answered" }), ask(2)], [reply({ choice: "Retry once", send_id })]));
  await act(async () => void (await made.services.sync.refreshThread("t1")));
  await screen.findByText(/You answered/);
  expect(screen.queryByRole("alert")).toBeNull();
});

const review = question("q_r", { review: true, choices: undefined, text_html: "<p>Good to ship?</p>" });
const button = (name: string | RegExp) => screen.getByRole<HTMLButtonElement>("button", { name });
const keepComment = () =>
  localStorage.setItem(
    "cadenza.unsent/home/answer/p_1.comments",
    JSON.stringify({ list: JSON.stringify([{ id: "c1", text: "Fix the legend" }]) }),
  );

/** An answer of the server that waits until the test lets it go. */
function held(body: object) {
  let go = () => {};
  const gate = new Promise<void>((done) => (go = done));
  const reply = async () => {
    await gate;
    return { body };
  };
  return { reply, go: () => act(async () => go()) };
}

describe("a decision never goes without the comments that wait", () => {
  const single = "/api/v1/questions/q_r/answer";

  it("while the server hasn't said yet that it takes both", async () => {
    keepComment();
    const features = held({ features: ["questions"] });
    const { f } = openArtifact(view([review]), {
      "GET /api/v1/version": features.reply,
      [`POST ${SEND}`]: () => ({ body: { send_id: "s", replies: [], open: 0 } }),
    });
    fireEvent.click(await screen.findByRole("button", { name: /^Approve/ }));
    expect(button(/^Approve/).disabled).toBe(true);
    expect(button(/^Request changes/).disabled).toBe(true);
    await features.go();
    expect(f.of("POST", single)).toHaveLength(0);
    fireEvent.click(button(/^Approve/));
    await waitFor(() => expect(f.of("POST", SEND)[0]?.body).toMatchObject({ comments: [{ text: "Fix the legend" }], review: {} }));
  });

  it("without a connection: it says that they are kept", async () => {
    keepComment();
    openArtifact(view([review]), { "GET /api/v1/version": () => Promise.reject(new Error("offline")) });
    // In the bar and under the review.
    expect(await screen.findAllByText("No connection. Your answers are saved on this device.")).toHaveLength(2);
    expect(screen.queryByRole("alert")).toBeNull();
    expect(button("Send all").disabled).toBe(true);
  });

  it("on a server that doesn't take both: it says so and keeps them", async () => {
    keepComment();
    const { f } = openArtifact(view([review]), { "GET /api/v1/version": () => ({ body: { features: [] } }) });
    expect((await screen.findAllByText(/can't send several answers together/)).length).toBeGreaterThan(0);
    for (const name of [/^Approve/, /^Request changes/, "Send all"]) expect(button(name).disabled).toBe(true);
    expect(f.calls.filter((c) => c.method === "POST" && /answer/.test(c.url))).toEqual([]);
    fireEvent.click(button("Remove: Fix the legend"));
    expect(button(/^Approve/).disabled).toBe(false);
  });
});

describe("words written in another tab while a send is on its way stay", () => {
  const key = "cadenza.unsent/home/answer/q_r.changes";
  const askForChanges = async () => {
    fireEvent.click(await screen.findByRole("button", { name: /^Request changes/ }));
    const box = within(await screen.findByRole("dialog"));
    fireEvent.change(box.getByRole("textbox"), { target: { value: "first" } });
    fireEvent.click(box.getByRole("button", { name: "Send" }));
  };

  it.each([
    ["with comments", true, SEND],
    ["alone", false, "/api/v1/questions/q_r/answer"],
  ])("a request for changes %s", async (_, comments, path) => {
    if (comments) keepComment();
    const answer = held({ reply: "r", send_id: "s", replies: [{ reply: "r" }], open: 0 });
    const { f } = openArtifact(view([review]), { ...version, [`POST ${path}`]: answer.reply });
    if (comments) await screen.findByText("Sends 1 comment");
    await askForChanges();
    await waitFor(() => expect(f.of("POST", path)).toHaveLength(1));
    localStorage.setItem(key, JSON.stringify({ text: "revised" }));
    await answer.go();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(localStorage.getItem(key)).toContain("revised");
  });
});

it("shows the answer that will be sent, also when another tab changed it in the queue", async () => {
  const key = "cadenza.unsent/home/answer/q_1";
  localStorage.setItem(key, JSON.stringify({ choice: "Retry once", queued: "1" }));
  const { f } = openArtifact(view([ask(1)]), { ...version, [`POST ${SEND}`]: () => ({ body: { send_id: "s", replies: [], open: 0 } }) });
  const card = await screen.findByRole("region", { name: "Waiting to be sent" });
  await waitFor(() => expect(button("Send all").disabled).toBe(false));
  localStorage.setItem(key, JSON.stringify({ choice: "Quarantine both", queued: "1" }));
  act(() => void window.dispatchEvent(new StorageEvent("storage", { key })));
  expect(card.textContent).toContain("Quarantine both");
  fireEvent.click(button("Send all"));
  await waitFor(() => expect(f.of("POST", SEND)[0]?.body).toMatchObject({ answers: [{ choice: "Quarantine both" }] }));
});

it("tells two proposals with the same question apart in the list", async () => {
  const same = (n: number, title: string) =>
    ask(n, { choices: undefined, ask_html: "<p>Title?</p>", text_html: `<p>Title? ${title}</p>`, proposal_html: `<p>${title}</p>` });
  localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ decision: "approve", queued: "1" }));
  openArtifact(view([same(1, "Old roads"), same(2, "New roads")]), version);
  fireEvent.click(await screen.findByRole("button", { name: "1 waiting" }));
  const list = within(await screen.findByRole("dialog"));
  expect(list.getByRole("button", { name: "Change: Title? · Old roads" })).toBeTruthy();
  expect(list.getByRole("button", { name: /^Title\? · New roads/ })).toBeTruthy();
});

it("has the words from before a Skip in the form of Answer after all, also once the agent has it", async () => {
  localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ note: "Half an answer" }));
  const skipped = reply({ skipped: true, delivered: true });
  openArtifact(view([ask(1, { choices: undefined, status: "answered" })], [skipped]), version);
  fireEvent.click(await screen.findByRole("button", { name: "Answer after all" }));
  expect(screen.getByRole<HTMLTextAreaElement>("textbox").value).toBe("Half an answer");
  expect(screen.queryByText("Not sent")).toBeNull();
});

it("shows only Send all, without arrows, when the single question at the top waits", async () => {
  localStorage.setItem("cadenza.unsent/home/answer/q_1", JSON.stringify({ choice: "Retry once", queued: "1" }));
  openArtifact(view([ask(1)]), version);
  expect(await screen.findByRole("button", { name: "Send all" })).toBeTruthy();
  expect(screen.queryByRole("group", { name: "Questions" })).toBeNull();
  expect(screen.queryByRole("button", { name: "Next open question" })).toBeNull();
});

it("is at the same question again after Back or a reload", async () => {
  const three = view([ask(1), ask(2), ask(3)]);
  openArtifact(three, version);
  const bar = () => screen.findByRole("group", { name: "Questions" });
  fireEvent.click(within(await bar()).getByRole("button", { name: "Next open question" }));
  expect((await bar()).textContent).toContain("2 of 3");
  // The browser keeps the state of the page you left, and gives it back.
  cleanup();
  openArtifact(three, version);
  expect((await bar()).textContent).toContain("2 of 3");
});
