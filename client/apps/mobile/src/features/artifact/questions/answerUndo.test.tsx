// The message after Send follows delivery of its own answer.
import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, renderHook, screen } from "@testing-library/react-native";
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

it("removes Undo from an approval when the agent has the decision", async () => {
  const { result } = await renderHook(useToast);
  const review = aQuestion({ review: true, choices: undefined });
  const s = await openArtifact(aView({ questions: [review] }), { answer: () => ({ reply: "r1" }) });
  s.shell.toast.mockImplementation(result.current.show);
  await fireEvent.press(screen.getByTestId("approve"));
  const message = result.current.toast!;
  expect(message.undo).toBeDefined();
  await s.arrives(
    aView({
      questions: [{ ...review, status: "answered" }],
      replies: [aReply({ question: review.id, kind: "answer", verdict: "approve", delivered: true })],
    }),
  );
  expect(result.current.toast?.text).toBe(message.text);
  expect(result.current.toast?.undo).toBeUndefined();
  message.undo?.();
  expect(s.sent("reply-take-back")).toEqual([]);
});

const question = aQuestion({ waiting: false });
const answered = (reply: ReturnType<typeof aReply>) => aView({ questions: [{ ...question, status: "answered" }], replies: [reply] });
const answer = () => aReply({ question: question.id, kind: "answer", choice: "Red", delivered: true });

async function one(response: () => unknown = () => ({ reply: "r1" })) {
  const { result } = await renderHook(useToast);
  const s = await openArtifact(aView({ questions: [question] }), { answer: response });
  s.shell.toast.mockImplementation(result.current.show);
  return { s, result };
}

it("starts without Undo if delivery arrived before Send returned", async () => {
  let release!: (value: { reply: string }) => void;
  const { s, result } = await one(() => new Promise((done) => (release = done)));
  await send();
  expect(result.current.toast).toBeNull();
  await s.arrives(answered(answer()));
  await act(async () => release({ reply: "r1" }));
  expect(result.current.toast?.text).toBeTruthy();
  expect(result.current.toast?.undo).toBeUndefined();
});

it("can take an answer back when an older server omits delivery", async () => {
  const { s, result } = await one();
  await send();
  const reply = answer();
  Reflect.deleteProperty(reply, "delivered");
  await s.arrives(answered(reply));
  await act(async () => result.current.toast?.undo?.());
  expect(s.sent("reply-take-back")).toEqual([{ params: { id: reply.id } }]);
});

it("removes Undo after the agent gets a skip", async () => {
  const { s, result } = await one();
  await fireEvent.press(screen.getByTestId("question-skip"));
  expect(result.current.toast?.undo).toBeDefined();
  await s.arrives(answered({ ...answer(), choice: undefined }));
  expect(result.current.toast?.undo).toBeUndefined();
});
