// The message after Send follows delivery of its own answer.
import { expect, it, jest } from "@jest/globals";
import { fireEvent, renderHook, screen } from "@testing-library/react-native";
import { useToast } from "../../../app/useToast";
import { aQuestion, aReply, aView } from "../../../test/artifact";
import { openArtifact } from "../../../test/openArtifact";

jest.mock("react-native-webview", () => ({ WebView: () => null }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const send = async () => {
  await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
  await fireEvent.press(screen.getByTestId("send-answer"));
};

it("keeps Undo when the earlier answer arrives but removes it when the agent has the newer answer", async () => {
  const { result } = await renderHook(useToast);
  const questions = ["a", "b"].map((id) => aQuestion({ id, waiting: false }));
  const replies = questions.map(({ id }) => aReply({ id: `r-${id}`, question: id, kind: "answer", choice: "Red", delivered: false }));
  const view = (sent: number, delivered: number) =>
    aView({
      questions: questions.map((q, i) => (i < sent ? { ...q, status: "answered" as const } : q)),
      replies: replies.slice(0, sent).map((r, i) => ({ ...r, delivered: i < delivered })),
    });
  let next = 0;
  const s = await openArtifact(view(0, 0), { answer: () => ({ reply: replies[next++]!.id }) });
  s.shell.toast.mockImplementation(result.current.show);
  await send();
  await fireEvent.press(screen.getByTestId("question-next"));
  await s.arrives(view(1, 0));
  await send();
  expect(next).toBe(2);
  const message = result.current.toast!;
  expect(message.undo).toBeDefined();
  await s.arrives(view(2, 1));
  expect(result.current.toast?.undo).toBe(message.undo);
  await s.arrives(view(2, 2));
  expect(result.current.toast?.text).toBe(message.text);
  expect(result.current.toast?.undo).toBeUndefined();
  expect(result.current.toast?.close).toBe(message.close);
  message.undo?.();
  expect(s.sent("reply-take-back")).toEqual([]);
});
