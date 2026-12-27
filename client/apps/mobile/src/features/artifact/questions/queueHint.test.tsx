// What Skip and Add to queue do is said above them on the first open question, until you have answered on this phone.
import { beforeEach, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, within } from "@testing-library/react-native";
import type { QuestionView } from "@cadenza/app-transport/api";
import type { HostQuestion } from "../../../lib/hostQuestions";
import { aQuestion, aView } from "../../../test/artifact";
import { noteMocks } from "../../../test/noteMocks";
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
jest.mock(
  "../../../native/secureStore",
  () => jest.requireActual<typeof import("../../../test/noteMocks")>("../../../test/noteMocks").secureStoreModule,
);

const HINT = "Add to queue saves your answer to send later. Skip tells the agent you won't answer.";
const post = {
  ...aView().posts[0]!,
  attachments: [{ index: 0, template: "x", data: { slots: [{ name: "goal", label: "Goal" }] } }],
};
const ask = (id: string, over: Partial<QuestionView> = {}) =>
  aQuestion({ id, post_id: "p1", waiting: false, text_html: `<p>${id}?</p>`, choices: ["Red", "Blue"], ...over });
const asking = (...questions: QuestionView[]) => aView({ posts: [post], questions });
const press = (id: string) => fireEvent.press(screen.getByTestId(id));
const hint = () => within(screen.getByTestId("top-questions")).queryByText(HINT);
/** What the page was last told to draw. */
const drawn = () => {
  const js = mockInject.mock.calls.map(([call]) => call).findLast((call) => call.includes("questions(")) ?? "";
  return JSON.parse(/questions\("p1",\s*(\[.*\])[,)]/s.exec(js)?.[1] ?? "[]") as HostQuestion[];
};

beforeEach(() => {
  mockInject.mockReset();
  noteMocks.reset();
});

it("says it on the only question, and still after you picked an answer", async () => {
  await openArtifact(asking(ask("a")));
  expect(hint()).toBeTruthy();
  await fireEvent.press(screen.getByText("Red"));
  expect(hint()).toBeTruthy();
});

it("says it on the first card only, and never again once you answered", async () => {
  await openArtifact(asking(ask("a"), ask("b")));
  expect(hint()).toBeTruthy();
  await press("question-next");
  expect(screen.getByText("b?")).toBeTruthy();
  expect(hint()).toBeNull();
  await press("question-skip");
  await screen.unmount();
  await openArtifact(asking(ask("c")));
  expect(screen.getByText("c?")).toBeTruthy();
  expect(hint()).toBeNull();
});

it("says it on a card the page draws at a part of the post", async () => {
  const at = { at: { attachment: 0, block: "goal" } };
  await openArtifact(asking(ask("a", at), ask("b", at)));
  await pageSays({ type: "ready" });
  expect(drawn().map((q) => q.hint)).toEqual([HINT]);
});

it("doesn't say it on a server without a queue", async () => {
  await openArtifact(asking(ask("a")), {}, []);
  expect(screen.getByText("a?")).toBeTruthy();
  expect(hint()).toBeNull();
});
