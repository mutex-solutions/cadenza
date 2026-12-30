// The questions of a version on the phone: at the top and at a part of the post, the bar, your own words in a sheet, and
// the queue until it is sent.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import { Linking, ScrollView } from "react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { ReadingPlace } from "../../../lib/readingPlace";
import type { QuestionView, ThreadView } from "@cadenza/app-transport/api";
import type { HostQuestion, QuestionAct } from "../../../lib/hostQuestions";
import { colorsFor } from "../../../lib/palette";
import { pickFiles } from "../../../native/files";
import { unsent } from "../../../lib/unsent";
import { screenReaderProblems } from "../../../test/a11y";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { fakeKeyboard } from "../../../test/keyboard";
import { openArtifact, pageSays } from "../../../test/openArtifact";
import { tap, withClock } from "../../../test/tap";
import { settle } from "../useSettled";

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
jest.mock("../../../native/files", () => ({ pickFiles: jest.fn() }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const p1 = {
  ...aView().posts[0]!,
  attachments: [
    {
      index: 0,
      template: "x",
      data: {
        slots: [
          { name: "goal", label: "Goal" },
          { name: "plan", label: "Plan" },
        ],
      },
    },
  ],
};
const at = (block: string) => ({ attachment: 0, block });
const ask = (id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, ...over });
const asking = (questions: QuestionView[], over: Partial<ThreadView> = {}) => aView({ posts: [p1], questions, ...over });

const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const button = (name: string | RegExp) => screen.getByRole("button", { name });
const bar = () => within(screen.getByTestId("question-bar"));
const taps = (id: string, tap: QuestionAct, choice?: number) =>
  pageSays({ type: "question", id, act: tap, ...(choice === undefined ? {} : { choice }) });
/** What the page was last told to draw. */
function drawn(): HostQuestion[] {
  const calls = mockInject.mock.calls.map(([js]) => js).filter((js) => js.includes("questions("));
  const js = calls[calls.length - 1] ?? "";
  const list = /questions\("p1",\s*(\[.*\])[,)]/s.exec(js)?.[1];
  return list ? (JSON.parse(list) as HostQuestion[]) : [];
}

const usual = settle.ms;
beforeEach(() => void mockInject.mockReset());
afterEach(() => void (settle.ms = usual));

describe("questions at the top", () => {
  it("say what the artifact is named after once: not on the card, nor as its first part", async () => {
    const slot = (name: string, html: string) => ({ name, block: "text", label: name, value: { html } });
    const data = { template: "decision", slots: [slot("what", "<p>Use Dark?</p>"), slot("why", "<p>For the demo.</p>")] };
    const post = { ...p1, attachments: [{ index: 0, template: "decision", data }] };
    const view = asking([ask("a", { text_html: "<p>Use Dark?</p>" })], { posts: [post] });
    await openArtifact({ ...view, thread: { ...view.thread, title: "Use Dark?" } });
    expect(within(screen.getByTestId("ask-card")).queryByText("Use Dark?")).toBeNull();
    expect(screen.getByTestId("artifact-title")).toHaveTextContent("Use Dark?");
    await pageSays({ type: "ready" });
    const render = mockInject.mock.calls.map(([js]) => js).findLast((js) => js.includes("For the demo."));
    expect(render).toBeTruthy();
    expect(render).not.toContain('"what"');
  });

  it("shows one at a time, with arrows between the open ones and what is left", async () => {
    await openArtifact(asking([ask("a"), ask("b"), ask("c")]));
    expect(screen.getAllByTestId("ask-card")).toHaveLength(1);
    expect(screen.getByText("a?")).toBeTruthy();
    expect(bar().getByText("1 of 3 · 3 left")).toBeTruthy();
    await press("question-next");
    expect(screen.getByText("b?")).toBeTruthy();
    expect(screen.queryByText("a?")).toBeNull();
    await press("question-previous");
    await press("question-previous");
    expect(screen.getByText("c?")).toBeTruthy();
    expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("has no bar for a single question", async () => {
    await openArtifact(asking([ask("a")]));
    expect(screen.getByTestId("ask-card")).toBeTruthy();
    expect(screen.queryByTestId("question-bar")).toBeNull();
  });

  it("marks what the agent recommends and never picks it for you", async () => {
    await openArtifact(asking([ask("a", { recommend: "Blue", reason: "Calmer." })]));
    const blue = screen.getByRole("radio", { name: "2. Blue, Recommended · Calmer." });
    expect(blue.props.accessibilityState.checked).toBe(false);
    expect(screen.getByTestId("send-answer").props.accessibilityState.disabled).toBe(true);
  });

  it("sends one answer at once, says what is still open and can be taken back", async () => {
    const s = await openArtifact(asking([ask("a"), ask("b")]));
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("send-answer");
    expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { choice: "Red" } }]);
    const [text, undo] = s.shell.toast.mock.calls[0]!;
    expect(text).toBe("Sent to Claude Code · 1 still open");
    await act(async () => undo?.());
    expect(s.sent("reply-take-back")).toEqual([{ params: { id: "r9" } }]);
  });

  it("sends once when Send is tapped twice", async () => {
    let done: (v: unknown) => void = () => undefined;
    const s = await openArtifact(asking([ask("a")]), { answer: () => new Promise((ok) => (done = ok)) });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    const send = screen.getByTestId("send-answer");
    await fireEvent.press(send);
    await fireEvent.press(send);
    expect(s.sent("answer")).toHaveLength(1);
    await act(async () => done({ reply: "r9" }));
  });

  it("skips a question at once, and Answer after all opens it again", async () => {
    const s = await openArtifact(asking([ask("a")]));
    await press("question-skip");
    expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { skip: true } }]);
    const skipped = aReply({ kind: "answer", question: "a", skipped: true, text: "", delivered: true });
    await s.arrives(asking([ask("a", { status: "answered" })], { replies: [skipped] }));
    await fireEvent.press(button("Answer after all"));
    await fireEvent.press(within(screen.getByTestId("answer-sheet")).getByRole("radio", { name: "1. Red" }));
    await press("answer-send");
    expect(s.sent("answer")[1]).toEqual({ params: { id: "a" }, body: { choice: "Red", again: true } });
  });

  it("keeps what you wrote when you skip, for Answer after all", async () => {
    unsent.keep("src1", "a", { note: "Maybe later" });
    const s = await openArtifact(asking([ask("a")]));
    await press("question-skip");
    const skipped = aReply({ kind: "answer", question: "a", skipped: true, text: "", delivered: true });
    await s.arrives(asking([ask("a", { status: "answered" })], { replies: [skipped] }));
    expect(screen.queryByText(/Not sent/)).toBeNull();
    await fireEvent.press(button("Answer after all"));
    expect(screen.getByTestId("answer-text").props.value).toBe("Maybe later");
    await press("answer-send");
    expect(s.sent("answer")[1]).toEqual({ params: { id: "a" }, body: { text: "Maybe later", again: true } });
  });

  it("isn't undone by the second tap of a double tap on Skip", async () => {
    const skipped = aReply({ id: "r1", question: "a", post: "p1", skipped: true, delivered: false });
    const s = await openArtifact(asking([ask("a"), ask("b")]));
    await withClock(async (later) => {
      later(1000);
      await tap(button("Skip"));
      await s.arrives(asking([ask("a", { status: "answered" }), ask("b")], { replies: [skipped] }));
      later(250);
      await tap(button("Answer after all"));
      expect(s.sent("reply-take-back")).toHaveLength(0);
      later(1000);
      await tap(button("Answer after all"));
      expect(s.sent("reply-take-back")).toHaveLength(1);
    });
  });

  it("shows bold words and opens links, in the question and in what is proposed", async () => {
    const open = jest.spyOn(Linking, "openURL").mockImplementation(async () => undefined);
    const text_html = '<p>Use <strong>red</strong> as in <a href="https://x.test/a">the plan</a>?</p>';
    await openArtifact(
      asking([
        ask("a", { text_html, ask_html: text_html, choices: undefined, proposal_html: '<p><a href="https://x.test/b">Red</a></p>' }),
      ]),
    );
    expect(screen.getByText("red")).toHaveStyle({ fontWeight: "700" });
    await fireEvent.press(screen.getByRole("link", { name: "the plan" }));
    await fireEvent.press(screen.getByRole("link", { name: "Red" }));
    expect(open.mock.calls).toEqual([["https://x.test/a"], ["https://x.test/b"]]);
    open.mockRestore();
  });

  it("keeps a proposal readable once you decided", async () => {
    const q = ask("a", { choices: undefined, proposal_html: "<p>Sync at night</p>", status: "answered" });
    await openArtifact(
      asking([q], { replies: [aReply({ kind: "answer", question: "a", decision: "reject", text: "", note: "Too slow" })] }),
    );
    expect(screen.getByTestId("answered-proposal")).toHaveTextContent("Sync at night");
    expect(screen.getByText("You rejected this · “Too slow”")).toBeTruthy();
  });

  it("answers a proposal: a change needs its new wording and can have a reason", async () => {
    const s = await openArtifact(asking([ask("a", { choices: undefined, proposal_html: "<p>Sync at night</p>", ask_html: "<p>OK?</p>" })]));
    expect(screen.getByText("OK?")).toBeTruthy();
    expect(screen.getByTestId("ask-proposal")).toHaveTextContent("Sync at night");
    const { edge: borderColor, muted } = colorsFor("light", null).colors;
    for (const ring of screen.getAllByTestId("choice-ring")) expect(ring).toHaveStyle({ borderColor: muted });
    await fireEvent.press(screen.getByRole("radio", { name: "2. Change" }));
    expect(screen.getByTestId("ask-note")).toHaveStyle({ borderColor });
    expect(screen.getByTestId("send-answer").props.accessibilityState.disabled).toBe(true);
    await press("ask-note");
    await fireEvent.changeText(within(screen.getByTestId("answer-sheet")).getByLabelText("The new wording"), "Sync hourly");
    expect(screen.getByTestId("answer-why").props.accessibilityLabelledBy).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Add a reason…"), "Fresher.");
    expect(screen.getByTestId("answer-text")).toHaveStyle({ borderColor });
    expect(screen.getByTestId("answer-why")).toHaveStyle({ borderColor });
    await press("answer-send");
    expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { decision: "change", text: "Sync hourly", note: "Fresher." } }]);
  });

  it("says a question was taken back, and keeps you there", async () => {
    const s = await openArtifact(asking([ask("a"), ask("b")]));
    await s.arrives(asking([ask("a", { status: "withdrawn" }), ask("b")]));
    expect(screen.getByText("Withdrawn")).toBeTruthy();
    expect(screen.getByText("Claude Code took this question back")).toBeTruthy();
    expect(screen.queryByText("b?")).toBeNull();
    expect(bar().getByText("1 left")).toBeTruthy();
  });

  it("folds more than three finished ones into a line that opens the list", async () => {
    const ids = ["a", "b", "c", "d"];
    const replies = ids.map((q) => aReply({ id: `r${q}`, kind: "answer", question: q, choice: "Red", text: "" }));
    const done = ids.map((id) => ask(id, { status: "answered" }));
    await openArtifact(asking([...done, ask("e", { status: "withdrawn" })], { replies }));
    expect(screen.queryByTestId("answered-card")).toBeNull();
    await fireEvent.press(screen.getByText("4 answered · 1 withdrawn · Show"));
    expect(screen.getAllByTestId("question-row")).toHaveLength(5);
    await fireEvent.press(button(/^b\?/));
    expect(screen.queryByTestId("question-sheet")).toBeNull();
    expect(screen.getByTestId("answered-card")).toHaveTextContent(/b\?/);
  });

  it("says All answered for a moment, then the bar goes", async () => {
    const s = await openArtifact(asking([ask("a"), ask("b")]));
    jest.useFakeTimers();
    try {
      const replies = ["a", "b"].map((q) => aReply({ id: `r${q}`, kind: "answer", question: q, choice: "Red", text: "" }));
      await s.arrives(asking([ask("a", { status: "answered" }), ask("b", { status: "answered" })], { replies }));
      expect(bar().getByText("All answered")).toBeTruthy();
      await act(async () => jest.advanceTimersByTime(4000));
      expect(screen.queryByTestId("question-bar")).toBeNull();
    } finally {
      jest.useRealTimers();
    }
  });
});

describe("your own words", () => {
  it("are typed in a sheet whose buttons stay above the keyboard, and closing it keeps them", async () => {
    const keyboard = fakeKeyboard();
    try {
      const s = await openArtifact(asking([ask("a")]));
      await press("ask-note");
      await fireEvent.changeText(screen.getByTestId("answer-text"), "Teal");
      await keyboard.show(300);
      expect(screen.getByTestId("answer-sheet-root")).toHaveStyle({ paddingBottom: 300 });
      // Beside what scrolls, not in it: a long question can't push the buttons under the keyboard.
      expect(within(screen.getByTestId("answer-sheet-scroll")).queryByTestId("answer-send")).toBeNull();
      expect(screenReaderProblems()).toEqual([]);
      await press("sheet-close");
      expect(screen.queryByTestId("answer-sheet")).toBeNull();
      expect(screen.getByRole("button", { name: "Write your own…: Teal" })).toBeTruthy();
      await press("ask-note");
      expect(screen.getByTestId("answer-text").props.value).toBe("Teal");
      await press("answer-send");
      expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { text: "Teal" } }]);
      expect(screen.queryByTestId("answer-sheet")).toBeNull();
    } finally {
      keyboard.restore();
    }
  });

  it("hold the version on screen while the sheet is open, and Android Back closes only the sheet", async () => {
    const s = await openArtifact(asking([ask("a")]));
    await press("ask-note");
    await s.arrives(asking([ask("a")], { posts: [p1, { ...p1, id: "p2", seq: 2, title: "Second" }] }));
    expect(screen.getByTestId("answer-sheet")).toBeTruthy();
    await fireEvent(screen.getByTestId("answer-sheet-root").parent!, "requestClose");
    expect(screen.queryByTestId("answer-sheet")).toBeNull();
    expect(screen.getByRole("tab", { name: /Version 1/ }).props.accessibilityState.selected).toBe(true);
  });

  it("say in the list what Add to queue and Skip do, while a question is open", async () => {
    await openArtifact(asking([ask("a"), ask("b")]), {}, ["questions"]);
    await press("question-list");
    expect(
      within(screen.getByTestId("question-sheet")).getByText(
        "Add to queue saves your answer to send later. Skip tells the agent you won't answer.",
      ),
    ).toBeTruthy();
  });

  it("can't change while they are on their way, and sending closes only its own sheet", async () => {
    let done: (v: unknown) => void = () => undefined;
    await openArtifact(asking([ask("a"), ask("b")]), { answer: () => new Promise((ok) => (done = ok)) });
    await press("ask-note");
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Teal");
    await press("answer-send");
    expect(screen.getByTestId("answer-text").props.editable).toBe(false);
    await press("sheet-close");
    await press("question-list");
    await act(async () => done({ reply: "r9" }));
    expect(screen.getByTestId("question-sheet")).toBeTruthy();
  });

  it("stay when sending fails, and the sheet says why", async () => {
    await openArtifact(asking([ask("a")]), {
      answer: () => {
        throw new PlainError("No connection");
      },
    });
    await press("ask-note");
    await fireEvent.changeText(screen.getByTestId("answer-text"), "Teal");
    await press("answer-send");
    expect(within(screen.getByTestId("answer-sheet")).getByText("No connection.")).toBeTruthy();
    expect(screen.getByTestId("answer-text").props.value).toBe("Teal");
  });
});

describe("questions at a part of the post", () => {
  const two = () => asking([ask("top"), ask("goal", { at: at("goal") }), ask("plan", { at: at("plan") })]);

  it("opens Files for the tapped part and leaves the other answer alone on cancel", async () => {
    unsent.keep("src1", "goal", { files: JSON.stringify([{ id: "1", name: "map.pdf", size: 4, type: "application/pdf" }]) });
    unsent.keep("src1", "plan", { note: "Later" });
    jest.mocked(pickFiles).mockResolvedValueOnce([]);
    await openArtifact(two());
    await pageSays({ type: "ready" });
    expect(drawn().map((q) => q.attach?.count)).toEqual([1, 0]);
    await taps("plan", "files");
    await fireEvent(screen.getByTestId("answer-sheet-root").parent!, "show");
    expect(pickFiles).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId("answer-text").props.value).toBe("Later");
    expect(drawn().map((q) => q.attach?.count)).toEqual([1, 0]);
  });

  it("are drawn by the page, and the arrows scroll to them", async () => {
    const scrollTo = jest
      .spyOn(ScrollView.prototype as unknown as { scrollTo: (to: object) => void }, "scrollTo")
      .mockImplementation(() => undefined);
    await openArtifact(two());
    await pageSays({ type: "ready" });
    expect(drawn().map((q) => [q.id, q.head])).toEqual([
      ["goal", "2 of 3 · Claude Code asks"],
      ["plan", "3 of 3 · Claude Code asks"],
    ]);
    expect(screen.getAllByTestId("ask-card")).toHaveLength(1);
    await fireEvent(screen.getByTestId("artifact-around"), "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 390, height: 500 } } });
    await press("question-next");
    expect(mockInject.mock.calls.some(([js]) => js.includes('where("goal")'))).toBe(true);
    await pageSays({ type: "where", id: "goal", px: 200 });
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 688, animated: true });
    expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
    scrollTo.mockRestore();
  });

  describe("while you scroll by hand", () => {
    const scroll = () => screen.getByTestId("artifact-scroll");
    const box = (id: string, y: number, height: number) =>
      fireEvent(screen.getByTestId(id), "layout", { nativeEvent: { layout: { x: 0, y, width: 390, height } } });
    const to = (y: number) => fireEvent.scroll(scroll(), { nativeEvent: { contentOffset: { x: 0, y } } });
    /** The page starts 500 down; its questions are 1000 and 2000 further. */
    const apart = [
      { id: "goal", top: 1000, bottom: 1300 },
      { id: "plan", top: 2000, bottom: 2300 },
    ];
    const open = async (list = apart, place?: ReadingPlace) => {
      const s = await openArtifact(two(), {}, ["questions"], place);
      await pageSays({ type: "ready" });
      await box("artifact-scroll", 0, 800);
      await box("artifact-around", 0, 500);
      await box("top-questions", 200, 250);
      await fireEvent(scroll(), "contentSizeChange", 390, 4000);
      await pageSays({ type: "places", list });
      return s;
    };

    it("the bar names the question on screen, and the arrows go on from there", async () => {
      await open();
      expect(bar().getByText("1 of 3 · 3 left")).toBeTruthy();
      await to(1300);
      expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
      await to(2300);
      expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
      // The top still shows its own question: scrolling changes no card.
      expect(screen.getByText("top?")).toBeTruthy();
      await press("question-previous");
      expect(mockInject.mock.calls.some(([js]) => js.includes('where("goal")'))).toBe(true);
      expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
    });

    it("the bar names the one you were at when you come back, until you scroll on", async () => {
      const back = { left: true, picked: "p1", question: "goal", y: 1300 };
      // Both on screen, and the other one nearer to where you read.
      const list = [
        { id: "goal", top: 850, bottom: 1000 },
        { id: "plan", top: 1050, bottom: 1300 },
      ];
      await open(list, back);
      await to(1300);
      expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
      await fireEvent(scroll(), "touchStart");
      await to(1520);
      expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
    });

    it("the bar goes on after you went to a question and then turned the page", async () => {
      await open([apart[0]!]);
      await press("question-next");
      await pageSays({ type: "where", id: "goal", px: 1000 });
      await to(1488);
      await fireEvent(scroll(), "touchStart");
      await to(1450);
      expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
      await pageSays({ type: "places", list: [{ id: "plan", top: 1000, bottom: 1300 }] });
      await to(500);
      await fireEvent(scroll(), "touchStart");
      await to(1300);
      expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
    });

    it("a screen reader says the bar after an arrow, not after scrolling", async () => {
      await open();
      const live = () => screen.getByTestId("question-count").props.accessibilityLiveRegion;
      await to(1300);
      expect(live()).toBe("none");
      await press("question-previous");
      expect(live()).toBe("polite");
    });

    it("the first arrow goes to the first question, also when it is on screen already", async () => {
      await openArtifact(asking([ask("goal", { at: at("goal") }), ask("plan", { at: at("plan") })]));
      await pageSays({ type: "ready" });
      await box("artifact-scroll", 0, 800);
      await pageSays({ type: "places", list: [{ id: "goal", top: 300, bottom: 500 }] });
      expect(bar().getByText("1 of 2 · 2 left")).toBeTruthy();
      await press("question-next");
      expect(mockInject.mock.calls.some(([js]) => js.includes('where("goal")'))).toBe(true);
      await press("question-next");
      expect(mockInject.mock.calls.some(([js]) => js.includes('where("plan")'))).toBe(true);
    });

    it("the bar doesn't name the ones an arrow passes on its way", async () => {
      await open();
      await press("question-previous");
      await pageSays({ type: "where", id: "plan", px: 2000 });
      await to(1300);
      expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
      await to(2488);
      await fireEvent(scroll(), "touchStart");
      await to(2400);
      expect(bar().getByText("3 of 3 · 3 left")).toBeTruthy();
      await to(1300);
      expect(bar().getByText("2 of 3 · 3 left")).toBeTruthy();
    });
  });

  describe("in a post with pages", () => {
    const pages = [
      { id: "one", title: "One", slots: ["goal"] },
      { id: "two", title: "Two", slots: ["plan"] },
    ];
    const paged = { ...p1, attachments: [{ ...p1.attachments[0]!, data: { ...(p1.attachments[0]!.data as object), pages } }] };
    const scroll = () => screen.getByTestId("artifact-scroll");
    const grows = (height: number) => fireEvent(scroll(), "contentSizeChange", 390, height);
    const opens = (page: string) => pageSays({ type: "page", postId: "p1", page, part: "", depth: 0, contents: false });
    let scrollTo: ReturnType<typeof jest.spyOn>;
    const setup = async (questions = [ask("top"), ask("goal", { at: at("goal") }), ask("plan", { at: at("plan") })]) => {
      scrollTo = jest
        .spyOn(ScrollView.prototype as unknown as { scrollTo: (to: object) => void }, "scrollTo")
        .mockImplementation(() => undefined) as never;
      await openArtifact(asking(questions, { posts: [paged] }));
      await pageSays({ type: "ready" });
      await opens("one");
      await fireEvent(screen.getByTestId("artifact-around"), "layout", {
        nativeEvent: { layout: { x: 0, y: 0, width: 390, height: 500 } },
      });
    };
    afterEach(() => scrollTo.mockRestore());

    it("counts open questions on the page the viewer opened", async () => {
      await setup([ask("top"), ask("goal", { at: at("goal") })]);
      expect(screen.getByTestId("question-count")).toHaveTextContent("1 question here · 1 left");
      expect(screen.getByText("2 left overall")).toBeTruthy();
      await opens("two");
      expect(screen.getByTestId("question-count")).toHaveTextContent("None here · 2 left overall");
    });

    it("the arrow ends at the question, not at the start of its part, once the page is laid out", async () => {
      await setup();
      await press("question-previous");
      await opens("two");
      await pageSays({ type: "scrollBy", px: 300 });
      await pageSays({ type: "where", id: "plan", px: 2000 });
      await grows(4000);
      expect(scrollTo).toHaveBeenLastCalledWith({ y: 2488, animated: false });
      // A picture above it loaded.
      await pageSays({ type: "where", id: "plan", px: 2400 });
      await grows(4400);
      expect(scrollTo).toHaveBeenLastCalledWith({ y: 2888, animated: false });
    });

    it("the arrow to a question at the top is not undone by the page before", async () => {
      await setup();
      await press("question-previous");
      await opens("two");
      await pageSays({ type: "scrollBy", px: 1300 });
      await pageSays({ type: "where", id: "plan", px: 2000 });
      await press("question-next");
      await grows(900);
      expect(scrollTo).toHaveBeenLastCalledWith({ y: 0, animated: false });
    });

    it("the screen is yours again once you touch it", async () => {
      await setup();
      await press("question-previous");
      await pageSays({ type: "where", id: "plan", px: 2000 });
      const before = scrollTo.mock.calls.length;
      await fireEvent(scroll(), "touchStart");
      await pageSays({ type: "where", id: "plan", px: 2400 });
      await grows(4400);
      expect(scrollTo).toHaveBeenCalledTimes(before);
    });
  });

  it("are answered there: a choice, your words in the sheet, the queue", async () => {
    await openArtifact(two());
    await pageSays({ type: "ready" });
    await taps("goal", "choose", 1);
    expect(drawn()[0]!.choices.map((c) => c.on)).toEqual([false, true]);
    await taps("goal", "write");
    await fireEvent.changeText(screen.getByTestId("answer-text"), "but darker");
    await press("answer-queue");
    expect(screen.queryByTestId("answer-sheet")).toBeNull();
    expect(drawn()[0]).toMatchObject({ open: false, state: "Waiting to be sent", said: "Blue · “but darker”", choices: [] });
    expect(bar().getByText("1 waiting")).toBeTruthy();
  });

  it("come before the first block of the page, and go to the top when the viewer can't find it", async () => {
    const data = { ...(p1.attachments[0]!.data as object), pages: [{ id: "one", slots: ["goal"] }] };
    const paged = { ...p1, attachments: [{ ...p1.attachments[0]!, data }] };
    const q = ask("a", { at: { attachment: 0, page: "one" } });
    await openArtifact(asking([q], { posts: [paged] }));
    await pageSays({ type: "ready" });
    expect(drawn().map((d) => [d.id, d.at])).toEqual([["a", { ...at("goal"), page: "one" }]]);
    await pageSays({ type: "unplaced", postId: "p1", ids: ["a"] });
    expect(screen.getByTestId("ask-card")).toBeTruthy();
  });

  it("go to the top when the page doesn't have their part", async () => {
    await openArtifact(asking([ask("goal", { at: at("goal") })]));
    await pageSays({ type: "ready" });
    expect(screen.queryByTestId("ask-card")).toBeNull();
    await pageSays({ type: "unplaced", postId: "p1", ids: ["goal"] });
    expect(screen.getByText("goal?")).toBeTruthy();
    expect(drawn()).toEqual([]);
  });
});

describe("the queue", () => {
  const three = () => asking([ask("a", { recommend: "Blue" }), ask("b", { recommend: "Red" }), ask("c", { choices: undefined })]);
  const queueFirst = async () => {
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("question-queue");
  };

  it("collects answers and sends them in one call", async () => {
    settle.ms = 0;
    const s = await openArtifact(three(), { "send-answers": () => ({ replies: [{}, {}], open: 1 }) });
    await queueFirst();
    expect(s.sent("answer")).toEqual([]);
    expect(bar().getByText("1 of 3 · 2 left")).toBeTruthy();
    await press("question-waiting");
    await fireEvent.press(button("Use recommended for the rest (1)"));
    expect(screen.queryByTestId("use-recommended")).toBeNull();
    // Send all is held back for a moment after that press.
    await act(async () => void (await new Promise((done) => setTimeout(done, 0))));
    await press("list-send-all");
    expect(s.sent("send-answers")).toEqual([
      {
        params: { id: "t1" },
        body: {
          send_id: expect.stringMatching(/^s_/),
          answers: [
            { question_id: "a", choice: "Red" },
            { question_id: "b", choice: "Red" },
          ],
        },
      },
    ]);
    expect(s.shell.toast).toHaveBeenCalledWith("Sent to Claude Code · 1 still open");
    expect(screen.queryByTestId("question-sheet")).toBeNull();
    expect(screen.queryByTestId("question-waiting")).toBeNull();
  });

  it("says quietly that there is no connection and the answers are kept", async () => {
    await openArtifact(three(), { version: () => Promise.reject(new PlainError("offline")) });
    await queueFirst();
    expect(bar().getByText("No connection. Your answers are saved on this device.")).toBeTruthy();
    expect(bar().queryByRole("alert")).toBeNull();
    expect(screen.getByTestId("question-send-all").props.accessibilityState.disabled).toBe(true);
  });

  it("keeps everything when sending fails, and sends the same again", async () => {
    let fail = true;
    const s = await openArtifact(three(), {
      "send-answers": () => {
        if (fail) throw new ApiError("offline", "Can't reach the server", 0);
        return { replies: [{}], open: 2 };
      },
    });
    await queueFirst();
    await press("question-send-all");
    expect(
      bar().getByText("The server didn't respond, so this may have gone through. Your answers are saved on this device."),
    ).toBeTruthy();
    expect(bar().queryByRole("alert")).toBeNull();
    expect(bar().getByText("1 waiting")).toBeTruthy();
    fail = false;
    await press("question-send-all");
    const [first, second] = s.sent("send-answers");
    expect(second).toEqual(first);
    expect(screen.queryByTestId("question-waiting")).toBeNull();
  });

  it("lets you change an answer or take it out, and lists only the open ones when asked", async () => {
    await openArtifact(three());
    await queueFirst();
    await press("question-waiting");
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(button("Change: a?"));
    expect(screen.queryByTestId("question-sheet")).toBeNull();
    expect(screen.getByRole("radio", { name: "1. Red" }).props.accessibilityState.checked).toBe(true);
    await press("question-queue");
    await press("question-waiting");
    await fireEvent.press(screen.getByRole("tab", { name: "Open" }));
    expect(screen.getAllByTestId("question-row")).toHaveLength(3);
    await fireEvent.press(button("Remove: a?"));
    expect(screen.queryByTestId("list-send-all")).toBeNull();
    expect(screen.getAllByTestId("question-row")).toHaveLength(3);
  });

  it("takes one answer out on a double tap, not the one that moves up too", async () => {
    await openArtifact(three());
    await queueFirst();
    await press("question-waiting");
    await fireEvent.press(button("Use recommended for the rest (1)"));
    await withClock(async (later) => {
      later(1000);
      await tap(button("Remove: a?"));
      later(200);
      await tap(button("Remove: b?"));
      expect(button("Remove: b?")).toBeTruthy();
    });
  });

  it("is still there after the app closed", async () => {
    const saved = new Map<string, string>();
    const store = {
      getItemAsync: async (k: string) => saved.get(k) ?? null,
      setItemAsync: async (k: string, v: string) => void saved.set(k, v),
      deleteItemAsync: async (k: string) => void saved.delete(k),
    };
    await unsent.load(store, "src1");
    await openArtifact(three());
    await queueFirst();
    await act(async () => undefined);
    const kept = new Map(saved);
    await screen.unmount();
    unsent.forget("src1");
    await act(async () => undefined);
    for (const [k, v] of kept) saved.set(k, v);
    await unsent.load(store, "src1");
    await openArtifact(three());
    expect(bar().getByText("1 waiting")).toBeTruthy();
  });

  it("keeps words that lost the race to copy", async () => {
    const s = await openArtifact(three());
    await queueFirst();
    await s.arrives(asking([ask("a", { status: "withdrawn" }), ask("b"), ask("c")]));
    expect(within(screen.getByTestId("unsent-card")).getByText("Red")).toBeTruthy();
    expect(screen.queryByTestId("question-waiting")).toBeNull();
  });

  it("isn't there on a server that can't take one: no queue, no Skip, one answer at a time", async () => {
    const s = await openArtifact(three(), {}, []);
    expect(screen.queryByTestId("question-queue")).toBeNull();
    expect(screen.queryByTestId("question-skip")).toBeNull();
    await press("question-list");
    expect(screen.queryByTestId("use-recommended")).toBeNull();
    await press("sheet-close");
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await press("send-answer");
    expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { choice: "Red" } }]);
  });
});

describe("a review", () => {
  const review = () => asking([aQuestion({ id: "ok", review: true, choices: undefined, post_id: "p1" })]);
  const spot = { attachment: 0, block: "goal", line: 12 };
  const collect = async (text: string) => {
    await press("review-comment");
    await pageSays({ type: "spot", postId: "p1", spot });
    await fireEvent.changeText(screen.getByTestId("comment-text"), text);
    await press("comment-queue");
  };

  it("collects comments on exact spots and sends them with your decision", async () => {
    const s = await openArtifact(review(), { "send-answers": () => ({ replies: [{}, {}], open: 0 }) });
    await pageSays({ type: "ready" });
    await collect("Shorter");
    expect(s.sent("add-reply")).toEqual([]);
    expect(screen.getByTestId("review-sends")).toHaveTextContent("Sends 1 comment");
    // With a comment to send, a request for changes needs no more words.
    await press("ask-changes");
    await fireEvent.press(button("Send"));
    expect(s.sent("send-answers")).toEqual([
      {
        params: { id: "t1" },
        body: {
          send_id: expect.any(String),
          comments: [{ post_id: "p1", kind: "comment", text: "Shorter", spot, send_id: expect.any(String) }],
          review: { question_id: "ok", verdict: "request_changes", post_id: "p1" },
        },
      },
    ]);
    expect(screen.queryByTestId("review-sends")).toBeNull();
  });

  it("asks for a reason only with a change", async () => {
    await openArtifact(asking([ask("a", { choices: undefined, proposal_html: "<p>Sync at night</p>" })]));
    await fireEvent.press(screen.getByRole("radio", { name: "1. Approve" }));
    await press("ask-note");
    expect(screen.getByTestId("answer-text")).toBeTruthy();
    expect(screen.queryByTestId("answer-why")).toBeNull();
  });

  it("never sends a decision with only part of the comments, and says how many are too many", async () => {
    const list = Array.from({ length: 101 }, (_, i) => ({ id: `c${i}`, text: `Comment ${i}` }));
    unsent.keep("src1", "p1.comments", { list: JSON.stringify(list) });
    const s = await openArtifact(review(), { "send-answers": () => ({ replies: [], open: 0 }) });
    const line = "Too much to send at once. Remove 1 comment first";
    expect(screen.getByTestId("review-sends")).toHaveTextContent(line);
    await press("approve");
    expect([...s.sent("send-answers"), ...s.sent("answer")]).toEqual([]);
    expect(within(screen.getByTestId("ask-card")).getByRole("alert")).toHaveTextContent(`${line}.`);
    expect(JSON.parse(unsent.read("src1", "p1.comments").list ?? "[]")).toHaveLength(101);
  });

  it.each([
    ["can't be asked", () => Promise.reject(new PlainError("offline")), "No connection. Your answers are saved on this device."],
    ["takes one thing at a time", () => ({ server: "0.3.3", features: [] }), /one by one/],
  ])("holds a decision back while comments wait and the server %s", async (_, version, says) => {
    unsent.keep("src1", "p1.comments", { list: JSON.stringify([{ id: "c1", text: "Shorter" }]) });
    const s = await openArtifact(review(), { version });
    expect(screen.getByTestId("review-sends")).toHaveTextContent(says);
    expect(screen.getByText("Shorter")).toBeTruthy();
    await press("approve");
    await press("question-send-all");
    expect([...s.sent("send-answers"), ...s.sent("answer")]).toEqual([]);
  });

  it("lets you change a collected comment, keeping its spot, or take it out", async () => {
    await openArtifact(review());
    await pageSays({ type: "ready" });
    await collect("Shorter");
    await fireEvent.press(button("Change: Shorter"));
    await fireEvent.changeText(screen.getByTestId("change-comment-text"), "Much shorter");
    await press("change-comment-keep");
    expect(JSON.parse(unsent.read("src1", "p1.comments").list ?? "[]")).toEqual([{ id: expect.any(String), text: "Much shorter", spot }]);
    await fireEvent.press(button("Remove: Much shorter"));
    expect(screen.queryByTestId("review-sends")).toBeNull();
  });
});

it("points to the questions that wait on another version, one line for each version", async () => {
  await openArtifact(asking([ask("a"), ask("b")], { posts: [p1, { ...p1, id: "p2", seq: 2, title: "Second" }] }));
  await fireEvent.press(screen.getByText("2 questions are still waiting on version 1 · Show"));
  expect(screen.getByRole("tab", { name: /Version 1/ }).props.accessibilityState.selected).toBe(true);
  expect(screen.getByText("a?")).toBeTruthy();
});
