// What a person can do wrong with questions on the phone, and what must not get lost by it.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import { questionWords } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import type { HostQuestion } from "../../../lib/hostQuestions";
import type { ReadingPlace } from "../../../lib/readingPlace";
import { unsent } from "../../../lib/unsent";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { openArtifact, pageSays } from "../../../test/openArtifact";

const mockInject = jest.fn<(js: string) => void>();
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: mockInject }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const slots = [
  { name: "goal", label: "Goal" },
  { name: "plan", label: "Plan" },
];
const p1 = { ...aView().posts[0]!, attachments: [{ index: 0, template: "x", data: { slots } }] };
const p2 = { ...p1, id: "p2", seq: 2, title: "Second" };
const ask = (id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, ...over });
const review = (post_id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id: "ok", review: true, choices: undefined, post_id, ...over });
const asking = (questions: QuestionView[], over: Partial<ThreadView> = {}) => aView({ posts: [p1], questions, ...over });

const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const selected = (tab: RegExp) => screen.getByRole("tab", { name: tab }).props.accessibilityState.selected as boolean;
/** The questions the page was last told to draw. */
function drawn(): HostQuestion[] {
  const calls = mockInject.mock.calls.map(([s]) => s).filter((s) => s.includes("questions("));
  const list = /questions\("p1",\s*(\[.*\])[,)]/s.exec(calls.at(-1) ?? "")?.[1];
  return list ? (JSON.parse(list) as HostQuestion[]) : [];
}
const comment = { list: JSON.stringify([{ id: "c1", text: "Shorter" }]) };

beforeEach(() => void mockInject.mockReset());

describe("a decision and its comments", () => {
  it("go together from Reply too, and only for the version on screen", async () => {
    unsent.keep("src1", "p2.comments", comment);
    const s = await openArtifact(asking([review("p2")], { posts: [p1, p2] }), { "send-answers": () => ({ replies: [{}, {}], open: 0 }) });
    const reply = async (version: RegExp) => {
      await fireEvent.press(screen.getByRole("tab", { name: version }));
      await press("artifact-more");
      await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
      return within(screen.getByTestId("reply-safe-area"));
    };
    // The review of a version that isn't on screen is a line that leads there, no buttons.
    expect((await reply(/Version 1/)).queryByTestId("approve")).toBeNull();
    await fireEvent.press(screen.getByRole("button", { name: "Close" }));
    await fireEvent.press((await reply(/Version 2/)).getByTestId("approve"));
    expect(s.sent("answer")).toEqual([]);
    expect(s.sent("send-answers")).toEqual([
      {
        params: { id: "t1" },
        body: expect.objectContaining({
          comments: [{ post_id: "p2", kind: "note", text: "Shorter", send_id: expect.any(String) }],
          review: { question_id: "ok", verdict: "approve", post_id: "p2" },
        }),
      },
    ]);
  });

  it("stay in sight when a newer version closed the review before you sent them", async () => {
    unsent.keep("src1", "p1.comments", comment);
    await openArtifact(asking([review("p1", { status: "replaced" })], { posts: [p1, p2] }));
    expect(selected(/Version 2/)).toBe(true);
    await fireEvent.press(screen.getByText("Unsent comments are still waiting on version 1 · Show"));
    expect(selected(/Version 1/)).toBe(true);
    expect(within(screen.getByTestId("question-bar")).getByText("1 waiting")).toBeTruthy();
    expect(screen.queryByTestId("comments-elsewhere")).toBeNull();
  });
});

it("says a newer version is here while collected comments keep you on this one, until you press Show", async () => {
  unsent.keep("src1", "p1.comments", comment);
  const s = await openArtifact(asking([review("p1")]), { "send-answers": () => ({ replies: [{}], open: 0 }) });
  const next = asking([review("p1", { status: "replaced" })], { posts: [p1, p2] });
  await s.arrives(next);
  expect(selected(/Version 1/)).toBe(true);
  expect(screen.getByTestId("newer-version")).toBeTruthy();
  await press("question-send-all");
  expect(unsent.read("src1", "p1.comments")).toEqual({});
  await s.arrives({ ...next });
  expect(selected(/Version 1/)).toBe(true);
  await press("newer-version");
  expect(selected(/Version 2/)).toBe(true);
});

it("draws the post and its questions again when the page loads again, as it does in another theme", async () => {
  await openArtifact(asking([ask("goal", { at: { attachment: 0, block: "goal" } })]));
  await pageSays({ type: "ready" });
  expect(drawn()).toHaveLength(1);
  mockInject.mockReset();
  await pageSays({ type: "ready" });
  expect(mockInject.mock.calls.some(([js]) => js.includes("render("))).toBe(true);
  expect(drawn()).toHaveLength(1);
});

describe("Send all", () => {
  const phone = (saved = new Map<string, string>()) => ({
    saved,
    getItemAsync: async (k: string) => saved.get(k) ?? null,
    setItemAsync: async (k: string, v: string) => void saved.set(k, v),
    deleteItemAsync: async (k: string) => void saved.delete(k),
  });
  afterEach(() => unsent.load(phone(), "src1"));
  const queueRed = async () => {
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
  };
  const offline = () => new ApiError("offline", "Can't reach the server", 0);

  it("has its id on the phone before anything goes to the server", async () => {
    const s = phone();
    await unsent.load(s, "src1");
    let onPhone: string | undefined;
    const o = await openArtifact(asking([ask("a")]), {
      "send-answers": () => {
        onPhone = s.saved.get("cadenza.unsent.src1") ?? "";
        return { replies: [{}], open: 0 };
      },
    });
    // The phone is still writing what was queued a moment ago.
    let free: () => void = () => undefined;
    const write = s.setItemAsync;
    s.setItemAsync = (k, v) => new Promise((done) => (free = () => void write(k, v).then(done)));
    await queueRed();
    await press("question-send-all");
    expect(o.sent("send-answers")).toEqual([]);
    for (let i = 0; i < 4; i++) await act(async () => free());
    expect(onPhone).toContain("send_id");
  });

  it("sends nothing when the phone can't keep the id of the send, and says why", async () => {
    const s = phone();
    await unsent.load(s, "src1");
    const o = await openArtifact(asking([ask("a")]));
    await queueRed();
    s.setItemAsync = () => Promise.reject(new Error("full"));
    await press("question-send-all");
    await act(async () => undefined);
    expect(o.sent("send-answers")).toEqual([]);
    expect(within(screen.getByTestId("question-bar")).getByRole("alert")).toHaveTextContent(/out of storage/);
    expect(unsent.read("src1", "a")).toMatchObject({ choice: "Red", queued: "1" });
  });

  it.each([
    ["an outage stays", offline(), questionWords.maybeSent],
    ["a refusal stays", new ApiError("conflict", "Not now", 409), "Not now."],
  ])("once the connection is back, the line of %s", async (_, error, said) => {
    await unsent.load(phone(), "src1");
    const o = await openArtifact(asking([ask("a")]), { "send-answers": () => Promise.reject(error) });
    await queueRed();
    await press("question-send-all");
    const lines = () => within(screen.getByTestId("question-bar")).queryAllByText(said);
    expect(lines()).toHaveLength(1);
    await o.becomes({ connection: "offline" });
    expect(lines()).toHaveLength(1);
    await o.becomes({ connection: "live" });
    expect(lines()).toHaveLength(1);
    expect(unsent.read("src1", "a")).toMatchObject({ queued: "1" });
  });

  it("uses the same id after a lost answer and a restart, so nothing goes twice", async () => {
    const s = phone();
    await unsent.load(s, "src1");
    const lost = { "send-answers": () => Promise.reject(offline()) };
    const first = await openArtifact(asking([ask("a")]), lost);
    await queueRed();
    await press("question-send-all");
    await screen.unmount();
    // The app starts again with only what the phone kept.
    const kept = phone(new Map(s.saved));
    await unsent.load(phone(), "src1");
    await unsent.forget("src1");
    await unsent.load(kept, "src1");
    const second = await openArtifact(asking([ask("a")]), { "send-answers": () => ({ replies: [{}], open: 0 }) });
    await press("question-send-all");
    const id = (calls: unknown[]) => (calls[0] as { body: { send_id: string } }).body.send_id;
    expect(id(second.sent("send-answers"))).toBe(id(first.sent("send-answers")));
  });

  it("brings nothing back when it fails after the person signed out", async () => {
    let fail: (e: Error) => void = () => undefined;
    await openArtifact(asking([ask("a")]), { "send-answers": () => new Promise((_, no) => (fail = no)) });
    await queueRed();
    await press("question-send-all");
    await unsent.forget("src1");
    await act(async () => fail(offline()));
    expect(unsent.read("src1", "a")).toEqual({});
    expect(unsent.read("src1", "t1.send")).toEqual({});
  });
});

it("an answer that fails after the person signed out doesn't come back", async () => {
  let fail: (e: Error) => void = () => undefined;
  await openArtifact(asking([ask("a")]), { answer: () => new Promise((_, no) => (fail = no)) });
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  await press("send-answer");
  await screen.unmount();
  await unsent.forget("src1");
  await act(async () => fail(new Error("offline")));
  expect(unsent.read("src1", "a")).toEqual({});
});

it("a later choice stays when the send of the one before fails, and when it arrives", async () => {
  for (const [settle, id] of [
    ["reject", "a"],
    ["resolve", "b"],
  ] as const) {
    const out: { resolve: (v: unknown) => void; reject: (e: Error) => void } = { resolve: () => undefined, reject: () => undefined };
    await openArtifact(asking([ask(id)]), { answer: () => new Promise((resolve, reject) => Object.assign(out, { resolve, reject })) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("send-answer");
    await fireEvent.press(screen.getByRole("radio", { name: "2. Blue" }));
    await act(async () => (settle === "reject" ? out.reject(new Error("offline")) : out.resolve({ reply: "r9" })));
    expect(unsent.read("src1", id).choice).toBe("Blue");
    await screen.unmount();
  }
});

describe("the words of a comment on a part", () => {
  const pick = async (block: string) => {
    await press("review-comment");
    await pageSays({ type: "spot", postId: "p1", spot: { attachment: 0, block } });
  };
  const text = () => screen.getByTestId("comment-text").props.value as string;
  const begin = async () => {
    const s = await openArtifact(asking([review("p1")]), { "add-reply": () => ({ reply: "r1" }) });
    await pageSays({ type: "ready" });
    await pick("goal");
    await fireEvent.changeText(screen.getByTestId("comment-text"), "A long remark about the goal");
    return s;
  };

  const replaced = asking([review("p1", { status: "replaced" })], { posts: [p1, p2] });

  it("keeps the part after the review closes and discards just that draft", async () => {
    const s = await begin();
    await s.arrives(replaced);
    await press("sheet-close");
    const card = within(screen.getByTestId("unsent-card"));
    expect(card.getByText("Goal: A long remark about the goal")).toBeTruthy();
    expect(s.sent("add-reply")).toEqual([]);
    await fireEvent.press(card.getByText("Discard"));
    expect(unsent.read("src1", "p1.spots")).toEqual({});
    await screen.unmount();
    await openArtifact(replaced);
    expect(screen.queryByTestId("unsent-card")).toBeNull();
    expect(screen.queryByTestId("comments-not-sent")).toBeNull();
  });

  it.each([true, false])("waits for a comment sent as a version arrives (accepted: %s)", async (accepted) => {
    let finish!: () => void;
    const s = await openArtifact(asking([review("p1")]), {
      "add-reply": () =>
        new Promise((resolve, reject) => {
          finish = () => (accepted ? resolve({ reply: "r1" }) : reject(new Error("offline")));
        }),
    });
    await pageSays({ type: "ready" });
    await pick("goal");
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Leave it");
    await press("comment-send");
    await s.arrives(replaced);
    expect(screen.queryByTestId("unsent-card", { includeHiddenElements: true })).toBeNull();
    await act(async () => finish());
    if (!accepted) {
      await press("sheet-close");
      expect(within(screen.getByTestId("unsent-card")).getByText("Goal: Leave it")).toBeTruthy();
      const { body } = s.sent("add-reply")[0] as { body: { send_id: string } };
      await s.arrives({ ...replaced, replies: [aReply({ kind: "comment", send_id: body.send_id })] });
    }
    expect(s.sent("add-reply")).toHaveLength(1);
    expect(screen.queryByTestId("unsent-card")).toBeNull();
    expect(unsent.read("src1", "p1.spots")).toEqual({});
  });

  it("are there again after the sheet was closed, and only for that part", async () => {
    await begin();
    await fireEvent.press(screen.getByTestId("sheet-close"));
    await pick("plan");
    expect(text()).toBe("");
    await fireEvent.press(screen.getByTestId("sheet-close"));
    await pick("goal");
    expect(text()).toBe("A long remark about the goal");
  });

  it("are there again after the app closed", async () => {
    const saved = new Map<string, string>();
    const phone = {
      getItemAsync: async (k: string) => saved.get(k) ?? null,
      setItemAsync: async (k: string, v: string) => void saved.set(k, v),
      deleteItemAsync: async (k: string) => void saved.delete(k),
    };
    await unsent.load(phone, "src1");
    await begin();
    await unsent.saved("src1");
    const stored = saved.get("cadenza.unsent.src1")!;
    expect(stored).toContain("A long remark about the goal");
    await screen.unmount();
    await unsent.forget("src1");
    saved.set("cadenza.unsent.src1", stored);
    await unsent.load(phone, "src1");
    await openArtifact(replaced);
    const card = within(screen.getByTestId("unsent-card"));
    expect(card.getByText("Goal: A long remark about the goal")).toBeTruthy();
    await fireEvent.press(card.getByText("Discard"));
    await unsent.saved("src1");
    expect(saved.has("cadenza.unsent.src1")).toBe(false);
  });

  it("go once they are sent or collected", async () => {
    const s = await begin();
    await press("comment-queue");
    expect(unsent.read("src1", "p1.spots")).toEqual({});
    await pick("goal");
    expect(text()).toBe("");
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Another");
    await press("comment-send");
    expect(s.sent("add-reply")).toHaveLength(1);
    expect(unsent.read("src1", "p1.spots")).toEqual({});
  });
});

it("Your replies shows each decision, note and skip, and which item it was about", async () => {
  const of = (id: string, over: object) => aReply({ id, kind: "answer", question: "a", text: "", delivered: true, ...over });
  const replies = [
    of("r1", { decision: "reject", note: "Too slow", key: "sync-nightly" }),
    of("r2", { decision: "approve", correction: true, key: "sync-nightly" }),
    of("r3", { question: "b", skipped: true }),
    of("r4", { question: "b", choice: "Red" }),
  ];
  const questions = [ask("a", { status: "answered", proposal_html: "<p>Nightly</p>" }), ask("b", { status: "answered" })];
  await openArtifact(asking(questions, { replies }));
  await press("artifact-more");
  await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
  const sent = within(screen.getByTestId("reply-safe-area"));
  expect(sent.getByText("You rejected this · “Too slow”")).toBeTruthy();
  expect(sent.getByText("You approved")).toBeTruthy();
  expect(sent.getAllByText("sync-nightly")).toHaveLength(2);
  expect(sent.getByText("You skipped this")).toBeTruthy();
  expect(sent.getByText("You answered Red")).toBeTruthy();
});

it("lets you collect answers after the app was opened without a connection, and holds them until the server answers", async () => {
  await openArtifact(asking([ask("a")]), { version: () => Promise.reject(new ApiError("offline", "Can't reach the server", 0)) });
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  expect(screen.queryByTestId("question-skip")).toBeNull();
  await press("question-queue");
  expect(within(screen.getByTestId("question-bar")).getByText("1 waiting")).toBeTruthy();
  expect(screen.getByTestId("question-send-all")).toBeDisabled();
});

describe("while Send all runs", () => {
  it("what is on its way can't be changed or taken out", async () => {
    unsent.keep("src1", "p1.comments", comment);
    let done: (v: unknown) => void = () => undefined;
    await openArtifact(asking([ask("a"), ask("b")]), { "send-answers": () => new Promise((ok) => (done = ok)) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
    await press("question-waiting");
    await press("list-send-all");
    expect(screen.getByTestId("question-take-out")).toBeDisabled();
    const list = within(screen.getByTestId("question-sheet"));
    for (const name of [/^Remove: a/, /^Change: a/, "Remove: Shorter", "Change: Shorter"]) {
      expect(list.getByRole("button", { name })).toBeDisabled();
    }
    await act(async () => done({ replies: [{}, {}], open: 1 }));
  });

  it("an error goes once the send turns out to have arrived", async () => {
    let id = "";
    const s = await openArtifact(asking([ask("a"), ask("b")]), {
      "send-answers": (o: { body: { send_id: string } }) => {
        id = o.body.send_id;
        throw new ApiError("offline", "Can't reach the server", 0);
      },
    });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
    await press("question-send-all");
    const line = () => within(screen.getByTestId("question-bar")).queryByText(questionWords.maybeSent);
    expect(line()).toBeTruthy();
    const reply = aReply({ kind: "answer", question: "a", choice: "Red", text: "", send_id: id });
    await s.arrives(asking([ask("a", { status: "answered" }), ask("b")], { replies: [reply] }));
    expect(screen.queryByTestId("question-waiting")).toBeNull();
    expect(line()).toBeNull();
  });
});

it("a change is written with the proposal in sight", async () => {
  await openArtifact(asking([ask("a", { choices: undefined, ask_html: "<p>Name?</p>", proposal_html: "<p>Keep up to date</p>" })]));
  await fireEvent.press(screen.getByRole("radio", { name: "2. Change" }));
  await press("ask-note");
  expect(within(screen.getByTestId("answer-sheet")).getByText(/Keep up to date/)).toBeTruthy();
});

it("a question taken back says who did it and when", async () => {
  const now = Date.now();
  const by = { session_id: "s_c0de", agent: "codex", machine: "vm-03" };
  const gone = ask("a", { status: "withdrawn", created_at: now - 86_400_000, closed_at: now - 7_200_000, asked_by: by });
  await openArtifact(asking([gone]));
  expect(screen.getByText("Codex took this question back · 2 h ago")).toBeTruthy();
});

it("Back shows the version, page and question you left, and scrolls to where you were", async () => {
  const place: ReadingPlace = {};
  const view = asking([ask("a"), ask("b"), ask("c"), ask("goal", { at: { attachment: 0, block: "goal" } })], { posts: [p1, p2] });
  await openArtifact(view, {}, ["questions"], place);
  const scroll = () => screen.getByTestId("artifact-scroll");
  expect(selected(/Version 2/)).toBe(true);
  await fireEvent.press(screen.getByRole("tab", { name: /Version 1/ }));
  await press("question-next");
  await press("question-next");
  await fireEvent(scroll(), "scroll", { nativeEvent: { contentOffset: { x: 0, y: 700 } } });
  await screen.unmount();

  await openArtifact(view, {}, ["questions"], place);
  expect(selected(/Version 1/)).toBe(true);
  expect(within(screen.getByTestId("question-bar")).getByText(/^3 of 4/)).toBeTruthy();
  expect(screen.getByText("c?")).toBeTruthy();
  await fireEvent(scroll(), "layout", { nativeEvent: { layout: { height: 800 } } });
  await fireEvent(scroll(), "contentSizeChange", 400, 900);
  expect(place.y).toBe(700);
  await fireEvent(scroll(), "contentSizeChange", 400, 3000);
  await screen.unmount();
  // Opened anew, it starts on the latest.
  await openArtifact(view);
  expect(selected(/Version 2/)).toBe(true);
});
