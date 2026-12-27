// Several agents ask on one artifact: each answer and comment that waits goes to its own agent, and to nobody until you
// choose when that agent can't get it.
import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, within } from "@testing-library/react-native";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { unsent } from "../../../lib/unsent";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";

jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const CLAUDE = { session_id: "s_c1aude", agent: "claude-code", machine: "laptop" };
const CODEX = { session_id: "s_c0de11", agent: "codex", machine: "vm-03" };
const p1 = { ...aView().posts[0]!, made_by: { kind: "agent", ...CLAUDE } } as PostView;
const ask = (id: string, asked_by: object, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, asked_by: asked_by as typeof CLAUDE, ...over });
const comment = { list: JSON.stringify([{ id: "c1", text: "Shorter" }]) };

const open = (questions: QuestionView[], editors: object[], more: Parameters<typeof openArtifact>[1] = {}) =>
  openArtifact(aView({ posts: [p1], questions }), {
    "artifact-access": () => ({ artifact_id: "t1", rule: "follow", grants: [], maker: CLAUDE, editors: [...editors] }),
    "send-answers": () => ({ replies: [], open: 0 }),
    ...more,
  });
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const queueRed = async () => {
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  await press("question-queue");
};

describe("Send all", () => {
  it("sends each answer and comment to its own agent, and names all that got something", async () => {
    unsent.keep("src1", "p1.comments", comment);
    const s = await open([ask("a", CLAUDE), ask("b", CODEX)], [CLAUDE, CODEX], {
      "send-answers": () => ({
        replies: [
          { reply: "1", to: CLAUDE },
          { reply: "2", to: CODEX },
          { reply: "3", to: CLAUDE },
        ],
        open: 0,
      }),
    });
    expect(screen.getByText(/Claude Code asks$/)).toBeTruthy();
    await queueRed();
    await press("question-next");
    expect(screen.getByText(/Codex asks$/)).toBeTruthy();
    expect(screen.getByText("Goes to Codex on vm-03")).toBeTruthy();
    await queueRed();
    await press("question-send-all");
    expect(s.sent("send-answers")).toEqual([
      {
        params: { id: "t1" },
        body: expect.objectContaining({
          answers: [
            { question_id: "a", choice: "Red", session_id: CLAUDE.session_id },
            { question_id: "b", choice: "Red", session_id: CODEX.session_id },
          ],
          comments: [{ post_id: "p1", kind: "note", text: "Shorter", session_id: CLAUDE.session_id, send_id: expect.any(String) }],
        }),
      },
    ]);
    expect(s.shell.toast.mock.calls.at(-1)?.[0]).toBe("Sent to Claude Code on laptop and Codex on vm-03");
    expect(screen.queryByTestId("question-waiting")).toBeNull();
  });

  it("waits until you choose who gets an answer whose agent is gone, and sends it there", async () => {
    unsent.keep("src1", "a", { choice: "Red", queued: "1" });
    const s = await open([ask("a", { ...CODEX, ended: true }), ask("b", CLAUDE)], [CLAUDE]);
    expect(within(screen.getByTestId("question-bar")).getByText(/^The agent these were for can't get them any more/)).toBeTruthy();
    expect(screen.getByTestId("question-send-all")).toBeDisabled();
    await press("question-waiting");
    const list = within(screen.getByTestId("question-sheet"));
    await fireEvent.press(list.getByRole("button", { name: "Send to Claude Code on laptop" }));
    await press("list-send-all");
    expect(s.sent("send-answers")).toEqual([
      {
        params: { id: "t1" },
        body: expect.objectContaining({ answers: [{ question_id: "a", choice: "Red", session_id: CLAUDE.session_id }] }),
      },
    ]);
  });

  it("keeps everything when the server refuses, and then offers the agents that can take it", async () => {
    const editors: object[] = [CLAUDE, CODEX];
    await open([ask("a", CODEX), ask("b", CLAUDE)], editors, {
      "send-answers": () => {
        editors.length = 1;
        throw Object.assign(new Error("Codex can't edit this any more"), { status: 409 });
      },
    });
    await queueRed();
    await press("question-send-all");
    expect(unsent.read("src1", "a")).toMatchObject({ choice: "Red", queued: "1" });
    expect(await screen.findByText(/^Codex on vm-03 can't edit this any more\. Send to:/)).toBeTruthy();
    expect(screen.getByTestId("question-send-all")).toBeDisabled();
  });

  it("waits until you choose who gets a comment on a version whose agent is gone", async () => {
    unsent.keep("src1", "p1.comments", comment);
    const s = await openArtifact(aView({ posts: [{ ...p1, made_by: { kind: "agent", ...CODEX, ended: true } } as PostView] }), {
      "artifact-access": () => ({ artifact_id: "t1", rule: "follow", grants: [], maker: CODEX, editors: [CLAUDE] }),
      "send-answers": () => ({ replies: [], open: 0 }),
    });
    expect(screen.getByTestId("question-send-all")).toBeDisabled();
    await press("question-waiting");
    await fireEvent.press(screen.getByRole("button", { name: "Send to Claude Code on laptop" }));
    await press("list-send-all");
    expect(s.sent("send-answers")[0]).toMatchObject({
      body: { comments: [{ post_id: "p1", kind: "note", text: "Shorter", session_id: CLAUDE.session_id, send_id: expect.any(String) }] },
    });
  });
});

it("a skip goes to the agent that asked, and the history names who got each answer", async () => {
  const s = await open([ask("a", CODEX)], [CLAUDE, CODEX]);
  await press("question-skip");
  expect(s.sent("answer")).toEqual([{ params: { id: "a" }, body: { skip: true, session_id: CODEX.session_id } }]);
  const reply = aReply({ kind: "answer", question: "a", choice: "Red", text: "", delivered: true, to: CODEX });
  await s.arrives(aView({ posts: [p1], questions: [ask("a", CLAUDE, { status: "answered" })], replies: [reply] }));
  expect(screen.getByText(/Codex has it$/)).toBeTruthy();
});
