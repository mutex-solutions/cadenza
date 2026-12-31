/** Several agents on one artifact: who made each version, who asks, and who gets what you write. */
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { PostView, QuestionView, ThreadView } from "@cadenza/app-transport/api";
import { aQuestion, aReply, aThread, aView, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { ArtifactScreen } from "./ArtifactScreen";

jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const CLAUDE = { session_id: "s_ma4e", agent: "claude-code", machine: "laptop" };
const CODEX = { session_id: "s_c0de11", agent: "codex", machine: "vm-03" };
const MAKES = { ...CLAUDE, ended: false, by: "maker" };
const MAY = { ...CODEX, ended: false, by: "grant" };
const post = (seq: number, made_by?: object, attachments: object[] = []) =>
  ({ id: `p${seq}`, seq, title: "Plan", summary_html: "<p>x</p>", attachments, created_at: 1, made_by }) as unknown as PostView;
const TEXT = { kind: "markdown", content: "Plan" };
const asked = (by: object | undefined, over: Partial<QuestionView> = {}) => ({ ...aQuestion(over), asked_by: by }) as QuestionView;

/** An artifact Claude Code made and Codex may edit, unless editors says otherwise. */
async function show(view: Partial<ThreadView>, opts: { editors?: object[]; maker?: object; answer?: () => unknown } = {}) {
  const s = {
    client: fakeClient({
      "access-requests": () => ({ requests: [] }),
      sessions: () => ({ sessions: [] }),
      "artifact-access": () => ({
        artifact_id: "t1",
        rule: "follow",
        hidden: false,
        readers: 0,
        maker: opts.maker ?? CLAUDE,
        grants: [],
        editors: [...(opts.editors ?? [MAKES, MAY])],
      }),
      answer: opts.answer ?? (() => ({ reply: "r1" })),
      "add-reply": () => ({ id: "r2" }),
      dismiss: () => undefined,
    }),
    sync: fakeSync({ t1: aView(view) }),
    shell: fakeShell(),
  };
  await renderInApp(<ArtifactScreen id="t1" bar={{ onBack: () => undefined }} />, s);
  return s;
}

describe("several agents on one artifact", () => {
  it("says who made the version on screen", async () => {
    await show({ posts: [post(1, { kind: "agent", ...CLAUDE }), post(2, { kind: "agent", ...CODEX })] });
    expect(screen.getByTestId("artifact-made-by")).toHaveTextContent("By Codex on vm-03");
    await fireEvent.press(screen.getByRole("tab", { name: /^Version 1/ }));
    expect(screen.getByTestId("artifact-made-by")).toHaveTextContent("By Claude Code on laptop");
  });
  it("tells your versions of a canvas from an agent's", async () => {
    await show({ thread: aThread({ kind: "canvas" }), posts: [post(1, { kind: "owner" }), post(2, { kind: "agent", ...CODEX })] });
    expect(screen.getByTestId("artifact-made-by")).toHaveTextContent("By Codex on vm-03");
    await fireEvent.press(screen.getByRole("tab", { name: /^Version 1/ }));
    expect(screen.getByTestId("artifact-made-by")).toHaveTextContent("By you");
    expect(screen.getByTestId("artifact-meta")).toHaveTextContent(/^Note · version 1 of 2/);
  });
  it("offers Reply and Comment on your own work only for a version an agent made", async () => {
    const posts = [post(1, { kind: "owner" }, [TEXT]), post(2, { kind: "agent", ...CODEX }, [TEXT])];
    await show({ thread: aThread({ kind: "canvas" }), posts });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    expect(screen.getByRole("menuitem", { name: "Reply" })).toBeTruthy();
    expect(screen.getByTestId("menu-comment")).toBeTruthy();
    await fireEvent.press(screen.getByRole("tab", { name: /^Version 1/, includeHiddenElements: true }));
    expect(screen.queryByRole("menuitem", { name: "Reply" })).toBeNull();
    expect(screen.queryByTestId("menu-comment")).toBeNull();
  });
  // A canvas's text is drawn outside the viewer: a tap on it picks nothing.
  it("doesn't offer Comment on a part on a version that is only text", async () => {
    await show({ thread: aThread({ kind: "canvas" }), posts: [post(1, { kind: "owner" }), post(2, { kind: "agent", ...CODEX })] });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    expect(screen.getByRole("menuitem", { name: "Reply" })).toBeTruthy();
    expect(screen.queryByTestId("menu-comment")).toBeNull();
  });
  it("shows and asks nothing of it on a server before 0.3.5", async () => {
    const s = await show({ posts: [post(1)], questions: [asked(undefined)] });
    expect(screen.queryByTestId("artifact-made-by")).toBeNull();
    expect(screen.queryByTestId("recipient")).toBeNull();
    expect(s.client.call).not.toHaveBeenCalledWith("artifact-access", expect.anything());
  });
  it("names the agent that asks, and the answer goes to that session and no other", async () => {
    const s = await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(CODEX)] });
    expect(screen.getByText(/^Codex asks/)).toBeTruthy();
    expect(await screen.findByText("Goes to Codex on vm-03")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /Red/ }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("answer", { params: { id: "q1" }, body: { choice: "Red", session_id: CODEX.session_id } }),
    );
  });
  it("lets you choose who gets the answer when the asker is gone", async () => {
    const gone = { session_id: "s_90ne", agent: "gemini", machine: "desk-1", ended: true };
    const s = await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(gone)] });
    expect(await screen.findByText("Gemini on desk-1's session has ended. Send to:")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /Red/ }));
    // Nobody is picked for you, and until you pick nothing goes.
    expect(screen.getByRole("button", { name: "Send to Claude Code on laptop" }).props.accessibilityState.selected).toBe(false);
    expect(screen.getByTestId("send-answer")).toBeDisabled();
    await fireEvent.press(screen.getByRole("button", { name: "Send to Codex on vm-03" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("answer", {
        params: { id: "q1" },
        body: { choice: "Red", session_id: CODEX.session_id },
      }),
    );
  });
  it("can't approve for an agent that is gone until you pick who gets it", async () => {
    const gone = { session_id: "s_90ne", agent: "gemini", machine: "desk-1", ended: true };
    const s = await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(gone, { review: true, post_id: "p1" })] });
    await screen.findByText("Gemini on desk-1's session has ended. Send to:");
    expect(screen.getByTestId("approve")).toBeDisabled();
    expect(screen.getByTestId("dismiss-review")).toBeEnabled();
    await fireEvent.press(screen.getByRole("button", { name: "Send to Claude Code on laptop" }));
    await fireEvent.press(screen.getByTestId("approve"));
    const message = "Approved. Sent to Claude Code on laptop";
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith(message, expect.any(Function), undefined, expect.any(Function)));
  });
  it("lets you dismiss a review that nobody can take, and not one its agent waits for", async () => {
    const review = { review: true, post_id: "p1" };
    const s = await show(
      { posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked({ ...CLAUDE, ended: true }, review)] },
      { editors: [] },
    );
    await fireEvent.press(await screen.findByTestId("dismiss-review"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("dismiss", { params: { id: "q1" } }));
    await screen.unmount();
    await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(CLAUDE, review)] });
    await screen.findByText("Goes to Claude Code on laptop");
    expect(screen.queryByTestId("dismiss-review")).toBeNull();
  });
  it("sends nothing to an agent that is gone, also when its name was not kept", async () => {
    await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked({ session_id: "s_90ne", ended: true })] });
    expect(await screen.findByText("That agent's session has ended. Send to:")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /Red/ }));
    expect(screen.getByTestId("send-answer")).toBeDisabled();
  });
  it("a note on your own version of an agent's work goes to that agent, or says it is gone", async () => {
    const note = async () => {
      await fireEvent.press(screen.getByTestId("artifact-more"));
      await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
      await fireEvent.changeText(await screen.findByLabelText("Your note"), "Shorter");
    };
    const s = await show({ posts: [post(1, { kind: "agent", ...CLAUDE }), post(2, { kind: "owner" })] });
    await note();
    expect(await screen.findByText("Goes to Claude Code on laptop")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Send note" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("add-reply", {
        body: {
          post_id: "p2",
          kind: "note",
          text: "Shorter",
          files: undefined,
          session_id: CLAUDE.session_id,
          send_id: expect.any(String),
        },
      }),
    );
    await screen.unmount();
    await show(
      { posts: [post(1, { kind: "agent", ...CLAUDE }), post(2, { kind: "owner" })] },
      { maker: { ...CLAUDE, ended: true }, editors: [MAY] },
    );
    await note();
    expect(await screen.findByText("Claude Code on laptop's session has ended. Send to:")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Send note" })).toBeDisabled();
  });
  it("Answer again names the agent that has the answer, and says before you write that it can't edit any more", async () => {
    const answered = {
      posts: [post(1, { kind: "agent", ...CLAUDE })],
      questions: [asked(CODEX, { status: "answered", waiting: false, post_id: "p1" })],
      replies: [aReply({ kind: "answer", question: "q1", text: undefined, choice: "Red", delivered: true, to: CODEX })],
    };
    const s = await show(answered);
    await fireEvent.press(await screen.findByTestId("answer-again"));
    expect(await screen.findByText("Goes to Codex on vm-03")).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /Blue/ }));
    await fireEvent.press(screen.getByTestId("answer-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("answer", {
        params: { id: "q1" },
        body: { choice: "Blue", again: true, session_id: CODEX.session_id },
      }),
    );
    await screen.unmount();
    await show(answered, { editors: [MAKES] });
    await fireEvent.press(await screen.findByTestId("answer-again"));
    expect(await screen.findByText(/^Codex on vm-03 can't edit this any more\. It can't get a new answer/)).toBeTruthy();
    // Nobody else is offered: a correction makes sense only to the one that has the answer.
    expect(screen.queryByRole("button", { name: /^Send to/ })).toBeNull();
    await fireEvent.press(screen.getByRole("radio", { name: /Blue/ }));
    expect(screen.getByTestId("answer-send")).toBeDisabled();
  });
  it("sends nothing when no agent can take it", async () => {
    const gone = { ...CLAUDE, ended: true };
    await show({ posts: [post(1, { kind: "agent", ...gone })], questions: [asked(gone)] }, { editors: [] });
    await waitFor(() => expect(screen.getByTestId("recipient")).toHaveTextContent(/no one to send it to/));
    await fireEvent.press(screen.getByRole("radio", { name: /Red/ }));
    expect(screen.getByTestId("send-answer")).toBeDisabled();
  });
  it("keeps the answer when it is refused, and offers the agents that can take it", async () => {
    const editors: object[] = [MAKES, MAY];
    const answer = () => {
      editors.length = 1;
      throw new Error("That agent can't edit this any more");
    };
    await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(CODEX)] }, { editors, answer });
    await screen.findByText("Goes to Codex on vm-03");
    await fireEvent.press(screen.getByRole("radio", { name: /Red/ }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect(await screen.findByRole("button", { name: "Send to Claude Code on laptop" })).toBeTruthy();
    expect(screen.getByRole("radio", { name: /Red/ }).props.accessibilityState.checked).toBe(true);
    expect(screen.getByTestId("send-answer")).toBeDisabled();
  });
  it("follows access: an agent that was removed gets no answer by accident", async () => {
    const editors: object[] = [MAKES, MAY];
    const s = await show({ posts: [post(1, { kind: "agent", ...CLAUDE })], questions: [asked(CODEX)] }, { editors });
    expect(await screen.findByText("Goes to Codex on vm-03")).toBeTruthy();
    editors.length = 1;
    await act(async () => s.sync.onChange.mock.calls.forEach(([f]) => f({ seq: 1, at: 1, kind: "access.revoked", thread: "t1" })));
    expect(await screen.findByText("Codex on vm-03 can't edit this any more. Send to:")).toBeTruthy();
  });
  it("a note goes to the agent that made the version, or the one you choose", async () => {
    const gone = { kind: "agent", session_id: "s_90ne", agent: "gemini", machine: "desk-1", ended: true };
    const s = await show({ posts: [post(1, gone)] });
    await fireEvent.press(screen.getByTestId("artifact-more"));
    await fireEvent.press(screen.getByRole("menuitem", { name: "Reply" }));
    await fireEvent.changeText(await screen.findByLabelText("Your note"), "Shorter");
    expect(await screen.findByRole("button", { name: "Send note" })).toBeDisabled();
    await fireEvent.press(await screen.findByRole("button", { name: "Send to Codex on vm-03" }));
    await fireEvent.press(screen.getByRole("button", { name: "Send note" }));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("add-reply", {
        body: { post_id: "p1", kind: "note", text: "Shorter", files: undefined, session_id: CODEX.session_id, send_id: expect.any(String) },
      }),
    );
  });
});
