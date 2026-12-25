import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { useState, type ComponentProps } from "react";
import { SafeAreaInsetsContext } from "react-native-safe-area-context";
import { AccessibilityInfo, Pressable, ScrollView } from "react-native";
import { Text } from "../../../ui/Text";
import { fireEvent, screen } from "@testing-library/react-native";
import { uploadFiles } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { pickPhotos } from "../../../native/photos";
import { aQuestion, aReply, aView, fakeClient, renderInApp } from "../../../test/artifact";
import { useQuestions } from "../questions/useQuestions";
import { EditorsContext, useEditors } from "../Recipient";
import { ReplyPanel as Panel } from "./ReplyPanel";

jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../../native/photos", () => ({ pickPhotos: jest.fn() }));

/** The panel with the questions of the version, as the artifact screen gives them. */
function ReplyPanel(props: Omit<ComponentProps<typeof Panel>, "questions">) {
  const editors = useEditors(props.view);
  const questions = useQuestions({
    ...props,
    agent: "Claude Code",
    editors,
    place: {},
    setSheet: () => undefined,
    toTop: () => undefined,
    seek: () => undefined,
  });
  return <Panel {...props} questions={questions} />;
}

const upload = jest.mocked(uploadFiles);
const pick = jest.mocked(pickPhotos);

function setup(view: ThreadView, server = "0.3.1") {
  const client = fakeClient({
    version: () => ({ server }),
    answer: () => ({ reply: "r9" }),
    dismiss: () => ({}),
    "add-reply": () => ({}),
  });
  const props = { onClose: jest.fn(), onSent: jest.fn() };
  return { client, props, ui: <ReplyPanel view={view} visible {...props} /> };
}

const btn = (name: string) => screen.getByRole("button", { name });

beforeEach(() => {
  upload.mockReset();
  upload.mockResolvedValue([]);
  pick.mockReset();
});

describe("ReplyPanel", () => {
  it("is hidden until visible", async () => {
    await renderInApp(<ReplyPanel view={aView()} visible={false} onClose={jest.fn()} onSent={jest.fn()} />, {});
    expect(screen.queryByRole("header", { name: "Reply" })).toBeNull();
  });
  it("keeps the whole reply panel clear of the status bar and navigation area", async () => {
    const s = setup(aView());
    await renderInApp(
      <SafeAreaInsetsContext.Provider value={{ top: 38, bottom: 20, left: 0, right: 0 }}>{s.ui}</SafeAreaInsetsContext.Provider>,
      s,
    );
    expect(screen.getByTestId("reply-safe-area")).toHaveStyle({ paddingTop: 38, paddingBottom: 20 });
  });
  it("Close closes it", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    expect(screen.getByRole("header", { name: "Reply" })).toBeTruthy();
    await fireEvent.press(btn("Close"));
    expect(s.props.onClose).toHaveBeenCalledTimes(1);
  });
  it("sends a note on the latest post", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    expect(btn("Send note").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("Your note"), " Ship it ");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", {
      body: { post_id: "p1", kind: "note", text: "Ship it", files: undefined },
    });
    expect(s.props.onSent).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText("Your note").props.value).toBe("");
  });
  it("answers an open review with the verdict path, through the answer call", async () => {
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const s = setup(aView({ questions: [q] }));
    await renderInApp(s.ui, s);
    expect(btn("Ask for changes")).toBeTruthy();
    await fireEvent.press(btn("Approve"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "approve", post_id: "p1" },
    });
    await fireEvent.press(btn("Ask for changes"));
    expect(btn("Send").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByLabelText("What should change"), "Use the new copy");
    await fireEvent.press(btn("Send"));
    expect(s.client.call).toHaveBeenLastCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Use the new copy", post_id: "p1" },
    });
  });
  it("names the work version the note is about, not counting a decision before it", async () => {
    const post = { seq: 1, summary_html: "", attachments: [], created_at: 1 };
    const decision = { ...post, id: "d1", seq: 2, title: "Purple sign?", question_only: true };
    const s = setup(
      aView({ posts: [{ ...post, id: "p1", title: "First draft" }, decision, { ...post, id: "p3", seq: 3, title: "Second draft" }] }),
    );
    await renderInApp(s.ui, s);
    expect(screen.getByText("About version 2: Second draft")).toBeTruthy();
  });
  it("keeps the post selected when the panel opened if a new round arrives while it is open", async () => {
    function Harness({ first, next }: { first: ThreadView; next: ThreadView }) {
      const [view, setView] = useState(first);
      return (
        <>
          <ReplyPanel view={view} visible onClose={() => undefined} onSent={() => undefined} />
          <Pressable testID="arrive" onPress={() => setView(next)}>
            <Text>Arrive</Text>
          </Pressable>
        </>
      );
    }
    const first = aView({ posts: [{ id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 }] });
    const next = aView({
      posts: [
        { id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 },
        { id: "p2", seq: 2, title: "Second round", summary_html: "", attachments: [], created_at: 2 },
      ],
    });
    const s = setup(first);
    await renderInApp(<Harness first={first} next={next} />, { client: s.client });
    expect(screen.getByText("About version 1: First draft")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("arrive"));
    expect(screen.getByText("There's a newer version. This goes with version 1, the one you were reading.")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Your note"), "For round 1");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", {
      body: expect.objectContaining({ post_id: "p1", kind: "note", text: "For round 1" }),
    });
  });
  it("disables a stale review's verdicts when a new round arrives while the panel is open", async () => {
    function Harness({ first, next }: { first: ThreadView; next: ThreadView }) {
      const [view, setView] = useState(first);
      return (
        <>
          <ReplyPanel view={view} visible onClose={() => undefined} onSent={() => undefined} />
          <Pressable testID="arrive" onPress={() => setView(next)}>
            <Text>Arrive</Text>
          </Pressable>
        </>
      );
    }
    const q = aQuestion({ review: true, choices: undefined, post_id: "p1" });
    const first = aView({
      questions: [q],
      posts: [{ id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 }],
    });
    const next = aView({
      questions: [q],
      posts: [
        { id: "p1", seq: 1, title: "First draft", summary_html: "", attachments: [], created_at: 1 },
        { id: "p2", seq: 2, title: "Second round", summary_html: "", attachments: [], created_at: 2 },
      ],
    });
    const s = setup(first);
    await renderInApp(<Harness first={first} next={next} />, { client: s.client });
    await fireEvent.press(screen.getByTestId("arrive"));
    expect(screen.getAllByText(/A new version arrived/).length).toBeGreaterThan(0);
    expect(screen.getByRole("button", { name: "Approve" }).props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("button", { name: "Approve" }));
    expect(s.client.call).not.toHaveBeenCalledWith("answer", expect.anything());
  });
  it("adds photos and uploads them with the note", async () => {
    const photo = { data: new Blob(["img"]), name: "p.webp", type: "image/webp" };
    const ref = { sha256: "s", size: 3, type: "image/webp", name: "p.webp" };
    pick.mockResolvedValue([photo]);
    upload.mockResolvedValue([ref]);
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Add photo"));
    expect(pick).toHaveBeenCalledWith("library", expect.any(Function));
    await pick.mock.calls[0]![1]!();
    expect(s.client.call).toHaveBeenCalledWith("pictures", expect.anything());
    expect(await screen.findByText("1 attached")).toBeTruthy();
    expect(btn("Send note").props.accessibilityState.disabled).toBe(false);
    await fireEvent.press(btn("Send note"));
    expect(upload).toHaveBeenCalledWith(s.client, [photo]);
    expect(s.client.call).toHaveBeenCalledWith("add-reply", { body: expect.objectContaining({ files: [ref], text: undefined }) });
  });
  it("shows why a photo couldn't be taken", async () => {
    pick.mockRejectedValue(new Error("Camera access is off"));
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Take photo"));
    expect(pick).toHaveBeenCalledWith("camera", expect.any(Function));
    expect(await screen.findByText("Camera access is off.")).toBeTruthy();
  });
  it("answers an ordinary open question with a choice, or dismisses it", async () => {
    const s = setup(aView({ questions: [aQuestion(), aQuestion({ id: "q2", status: "answered", text_html: "Old?" })] }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("The agent is waiting for this")).toBeTruthy();
    expect(screen.queryByText("Old?")).toBeNull();
    expect(btn("Send answer").props.accessibilityState.disabled).toBe(true);
    await fireEvent.press(screen.getByRole("radio", { name: "Blue" }));
    await fireEvent.press(btn("Send answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { choice: "Blue", text: undefined, files: undefined },
    });
    await fireEvent.press(btn("Dismiss"));
    expect(s.client.call).toHaveBeenCalledWith("dismiss", { params: { id: "q1" } });
    expect(s.props.onSent).toHaveBeenCalledTimes(2);
  });
  it("asks only the question you are at when there are many, and leaves a proposal to its card", async () => {
    const proposal = aQuestion({ id: "q3", choices: undefined, proposal_html: "<p>Do it</p>", text_html: "<p>OK?</p>" });
    const s = setup(aView({ questions: [aQuestion(), aQuestion({ id: "q2", text_html: "<p>Which size?</p>", created_at: 9e12 })] }));
    const out = await renderInApp(s.ui, s);
    expect(screen.getByText("Which colour?")).toBeTruthy();
    expect(screen.queryByText("Which size?")).toBeNull();
    await out.unmount();
    const t = setup(aView({ questions: [proposal] }));
    await renderInApp(t.ui, t);
    expect(screen.queryByRole("button", { name: "Send answer" })).toBeNull();
  });
  it("sends an answer with a photo to the agent you picked when the asker is gone", async () => {
    const codex = { session_id: "s_c0de11", agent: "codex", machine: "vm-03", by: "grant" };
    const access = { artifact_id: "t1", rule: "follow", hidden: false, readers: 1, grants: [], editors: [codex] };
    const file = { sha256: "s1", size: 3, type: "image/webp", name: "shot.webp" };
    pick.mockResolvedValue([{ data: new Blob(["img"]), name: "shot.webp", type: "image/webp" }]);
    upload.mockResolvedValue([file]);
    const s = setup(
      aView({ questions: [aQuestion({ asked_by: { session_id: "s_90ne", agent: "gemini", machine: "desk", ended: true } })] }),
    );
    await renderInApp(<EditorsContext.Provider value={{ access, reload: () => undefined }}>{s.ui}</EditorsContext.Provider>, s);
    await fireEvent.press(screen.getByRole("radio", { name: "Blue" }));
    await fireEvent.press(screen.getAllByRole("button", { name: "Add photo" })[0]!);
    expect(await screen.findByText("1 attached")).toBeTruthy();
    expect(btn("Send answer")).toBeDisabled();
    await fireEvent.press(btn("Send to Codex on vm-03"));
    await fireEvent.press(btn("Send answer"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { choice: "Blue", text: undefined, files: [file], session_id: codex.session_id },
    });
  });
  it("shows a failed send", async () => {
    const s = setup(aView());
    s.client.call.mockRejectedValueOnce(new Error("Offline"));
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Hi");
    await fireEvent.press(btn("Send note"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    expect(s.props.onSent).not.toHaveBeenCalled();
    expect(screen.getByLabelText("Your note").props.value).toBe("Hi");
  });
  it("lists replies already sent with whether the agent picked them up", async () => {
    const view = aView({
      replies: [
        aReply({ id: "r1", kind: "answer", choice: "Red", question_text: "<p>Which colour?</p>", delivered: true, agent_reply: "On it" }),
        aReply({ id: "r2", kind: "verdict", verdict: "approve", text: undefined }),
      ],
    });
    const s = setup(view);
    await renderInApp(s.ui, s);
    expect(screen.getByText("Your replies")).toBeTruthy();
    expect(screen.getByText(/^You answered Red/)).toBeTruthy();
    expect(screen.getByText("Agent: On it")).toBeTruthy();
    expect(screen.getByText("Delivered to the agent")).toBeTruthy();
    expect(screen.getByText("Approved")).toBeTruthy();
    expect(screen.getByText("Not picked up yet")).toBeTruthy();
  });
  it("points a request for changes at a part, as the card on the artifact does", async () => {
    const file = { sha256: "s", size: 3, type: "image/webp", name: "shot.webp" };
    const posts = [{ ...aView().posts[0]!, attachments: [{ index: 0, file }] }];
    const s = setup(aView({ posts, questions: [aQuestion({ review: true, choices: undefined, post_id: "p1" })] }), "0.3.2");
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Ask for changes"));
    await fireEvent.press(btn("shot.webp"));
    await fireEvent.changeText(screen.getByLabelText("What should change"), "Crop it");
    await fireEvent.press(btn("Send"));
    expect(s.client.call).toHaveBeenCalledWith("answer", {
      params: { id: "q1" },
      body: { verdict: "request_changes", text: "Crop it", post_id: "p1", spot: { attachment: 0 } },
    });
  });
  it("says which verdict corrected which", async () => {
    const said = { kind: "answer", question: "q1", delivered: true } as const;
    const replies = [
      aReply({ ...said, id: "r1", verdict: "approve", text: undefined }),
      aReply({ ...said, id: "r2", verdict: "request_changes", text: "Not yet", correction: true }),
    ];
    const s = setup(aView({ replies }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("Delivered to the agent · You corrected this since")).toBeTruthy();
    expect(screen.getByText("Correction · Delivered to the agent")).toBeTruthy();
  });
  it("says when the session of a waiting correction has ended", async () => {
    const s = setup(aView({ replies: [aReply({ kind: "answer", question: "q1", correction: true, session_ended: true })] }));
    await renderInApp(s.ui, s);
    expect(screen.getByText("Correction · Not picked up: the agent's session has ended")).toBeTruthy();
  });
  it("writes on the version on screen, and keeps an unsent note for it", async () => {
    const [p1] = aView().posts;
    const s = setup(aView({ posts: [p1!, { ...p1!, id: "p2", seq: 2, title: "Second draft" }] }));
    const panel = <ReplyPanel view={aView({ posts: [p1!, { ...p1!, id: "p2", seq: 2 }] })} postId="p1" visible {...s.props} />;
    const first = await renderInApp(panel, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Tighter");
    await first.unmount();
    await renderInApp(panel, s);
    expect(screen.getByLabelText("Your note").props.value).toBe("Tighter");
    await fireEvent.press(btn("Send note"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", { body: expect.objectContaining({ post_id: "p1", text: "Tighter" }) });
  });
  it("has no reply form before the first post", async () => {
    const s = setup(aView({ posts: [] }));
    await renderInApp(s.ui, s);
    expect(screen.queryByLabelText("Your note")).toBeNull();
    expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
  });
  it("opens at the reply whose pin was tapped, until you touch the sheet", async () => {
    const focus = jest.spyOn(AccessibilityInfo, "sendAccessibilityEvent").mockImplementation(() => undefined);
    const reader = jest.spyOn(AccessibilityInfo, "isScreenReaderEnabled").mockResolvedValue(true);
    const scrollTo = jest.spyOn(ScrollView.prototype, "scrollTo").mockImplementation(() => undefined);
    const spot = { attachment: 0 };
    const view = aView({ replies: [aReply({ id: "r1", kind: "comment", spot }), aReply({ id: "r2", kind: "comment", spot })] });
    const s = setup(view);
    await renderInApp(<ReplyPanel view={view} visible at="r2" {...s.props} />, s);
    const laidOut = (id: string, y: number) =>
      fireEvent(screen.getByTestId(`reply-${id}`), "layout", { nativeEvent: { layout: { x: 0, y, width: 300, height: 90 } } });
    await laidOut("r1", 500);
    expect(scrollTo).not.toHaveBeenCalled();
    await laidOut("r2", 640);
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 626, animated: false });
    expect(focus).toHaveBeenCalledTimes(1);
    await fireEvent(screen.getByTestId("reply-scroll"), "touchStart");
    await laidOut("r2", 700);
    expect(scrollTo).toHaveBeenCalledTimes(1);
    for (const spy of [focus, reader, scrollTo]) spy.mockRestore();
  });
});
