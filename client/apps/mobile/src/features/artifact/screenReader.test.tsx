// What a screen reader says by itself on an artifact when something fails, what its fields are called, and the quiet
// text on its tinted cards.
import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { AccessibilityInfo, Platform } from "react-native";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { colorsFor } from "../../lib/palette";
import { aQuestion, aReply, aView, anAccessRequest, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { openArtifact } from "../../test/openArtifact";
import { AccessCard } from "./AccessCard";
import { AccessSheet } from "./AccessSheet";
import { ArtifactBar } from "./ArtifactBar";
import { ArtifactScreen } from "./ArtifactScreen";
import { QuestionCard } from "./reply/QuestionCard";
import { ReplyForm } from "./reply/ReplyForm";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: (props: object) => React.createElement(View, { ...props, testID: "webview" }) };
});
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const { colors } = colorsFor("light", null);
const fails = () => Promise.reject(new PlainError("Server down"));
const isSaid = async (text: string | RegExp) => expect((await screen.findByText(text)).props.accessibilityLiveRegion).toBe("polite");

const answered = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
const answer = aReply({ id: "r1", question: "q1", choice: "Blue", text: "", delivered: false });

describe("an error is said when it appears", () => {
  const screenWith = async (error: Error, connection?: string) => {
    const sync = fakeSync({});
    if (connection) (sync.getState() as { connection: string }).connection = connection;
    let refuse = () => {};
    sync.openThread.mockReturnValue(new Promise((_, no) => (refuse = () => no(error))) as never);
    const client = fakeClient({ "access-requests": () => ({ requests: [] }), sessions: () => ({ sessions: [] }) });
    await renderInApp(<ArtifactScreen id="t1" sourceName="Home" bar={{ onBack: jest.fn() }} />, { client, sync, shell: fakeShell() });
    expect(screen.getByText("Loading…").props.accessibilityLiveRegion).toBe("none");
    await act(async () => refuse());
  };
  it("when an artifact doesn't open", async () => {
    await screenWith(new PlainError("Not allowed"));
    await isSaid("Not allowed.");
  });
  it("when its source is out of reach and it isn't saved", async () => {
    await screenWith(new ApiError("offline", "Can't reach the Cadenza server.", 0), "offline");
    await isSaid(/^Can't reach Home, and this isn't saved/);
  });
  it("under the title, when something about an open one fails", async () => {
    await openArtifact(aView(), { "access-requests": fails });
    await isSaid("Server down.");
  });
  it("when an answer isn't sent", async () => {
    await openArtifact(aView({ questions: [aQuestion({ id: "q1", post_id: "p1" })] }), { answer: fails });
    await fireEvent.press(screen.getByRole("radio", { name: "1. Red" }));
    await fireEvent.press(screen.getByTestId("send-answer"));
    expect((await screen.findByText("Server down.")).props.accessibilityRole).toBe("alert");
    await isSaid("Server down.");
  });
  it("when an answer can't be taken back", async () => {
    await openArtifact(aView({ questions: [answered], replies: [answer] }), { "reply-take-back": fails });
    await fireEvent.press(screen.getByRole("button", { name: "Change your answer" }));
    await isSaid("Server down.");
  });
  it("when a request can't be decided", async () => {
    const client = fakeClient({ "access-request-decide": fails });
    await renderInApp(<AccessCard req={anAccessRequest()} onDone={jest.fn()} />, {
      client,
      shell: fakeShell(),
    });
    await fireEvent.press(screen.getByRole("button", { name: /^Allow on / }));
    await isSaid("Server down.");
  });
});

describe("the access sheet", () => {
  const access = { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 };
  it("says that it didn't load", async () => {
    await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, {
      client: fakeClient({ "artifact-access": fails, machines: () => ({ machines: [] }) }),
      shell: fakeShell(),
    });
    await isSaid("Server down.");
  });
  it("says a change that failed, and the same again the next time, also on an iPhone", async () => {
    const os = Platform.OS;
    Platform.OS = "ios";
    try {
      const say = jest.spyOn(AccessibilityInfo, "announceForAccessibilityWithOptions").mockClear();
      const client = fakeClient({ "artifact-access": () => access, machines: () => ({ machines: [] }), "artifact-access-set": fails });
      await renderInApp(<AccessSheet id="t1" onClose={jest.fn()} />, { client, shell: fakeShell() });
      for (const times of [1, 2]) {
        await fireEvent.press(await screen.findByRole("radio", { name: /^Only you/ }));
        await isSaid("Server down.");
        expect(say.mock.calls.map(([text]) => text)).toEqual(Array(times).fill("Server down."));
      }
    } finally {
      Platform.OS = os;
    }
  });
});

/** The text on screen a field is tied to: with an example in it, or something written, TalkBack says no other name. */
function nameOf(testID: string): unknown {
  const by = screen.getByTestId(testID).props.accessibilityLabelledBy as string;
  const [text] = by ? screen.root!.queryAll((n) => n.props.nativeID === by) : [];
  return text?.props.children;
}

describe("a field to write in has a name", () => {
  const app = { client: fakeClient(), shell: fakeShell() };
  it("in the reply sheet", async () => {
    await renderInApp(<ReplyForm post={{ id: "p1", title: "Draft" }} onSent={jest.fn()} colors={colors} />, app);
    expect(nameOf("reply-note")).toBe("Your note");
  });
  it("for an answer, with that it is optional beside choices", async () => {
    const view = await renderInApp(<QuestionCard q={aQuestion({ choices: ["Red"] })} mine colors={colors} onSent={jest.fn()} />, app);
    expect(nameOf("reply-answer")).toBe("Add a note (optional)");
    await view.unmount();
    await renderInApp(<QuestionCard q={aQuestion({ choices: undefined })} mine colors={colors} onSent={jest.fn()} />, app);
    expect(nameOf("reply-answer")).toBe("Your answer");
  });
  it("in the sheet for your own words, by its title, and by a label when you answer again", async () => {
    await openArtifact(aView({ questions: [aQuestion({ id: "q1", post_id: "p1" })] }));
    await fireEvent.press(screen.getByTestId("ask-note"));
    expect(nameOf("answer-text")).toBe("Write your own…");
    expect(screen.getAllByText("Write your own…").filter((t) => t.props.accessibilityRole === "header")).toHaveLength(1);
    await screen.unmount();
    await openArtifact(aView({ questions: [answered], replies: [{ ...answer, delivered: true }] }));
    await fireEvent.press(screen.getByTestId("answer-again"));
    expect(nameOf("answer-text")).toBe("Write your own…");
  });
});

it("draws quiet text on tinted cards strong enough", async () => {
  const strong = { color: colors.mutedOnFill };
  await renderInApp(<AccessCard req={anAccessRequest()} onDone={jest.fn()} />, {
    client: fakeClient(),
    shell: fakeShell(),
  });
  expect(screen.getByText(/It can't see the contents/)).toHaveStyle(strong);
  await screen.unmount();
  await openArtifact(aView({ questions: [answered], replies: [answer] }));
  expect(screen.getByTestId("asked")).toHaveStyle(strong);
  await screen.unmount();
  await openArtifact(aView({ questions: [aQuestion({ id: "q1", post_id: "p1" })] }));
  expect(screen.getByText("Write your own…")).toHaveStyle(strong);
});

it("the bar at the top grows with large text", async () => {
  const props = { onBack: jest.fn(), onReply: jest.fn(), onChanged: jest.fn() };
  await renderInApp(<ArtifactBar view={aView()} {...props} />, { client: fakeClient(), shell: fakeShell() });
  const back = screen.getByRole("button", { name: "Back to the library" });
  expect(back).toHaveStyle({ minHeight: 44 });
  expect(back).not.toHaveStyle({ height: 44 });
  expect(back.parent).not.toHaveStyle({ height: 48 });
});

it("draws who gets the answer strong enough on a tinted card", async () => {
  const asked_by = { session_id: "s1", agent: "codex", machine: "vm-03" };
  await openArtifact(aView({ questions: [aQuestion({ id: "q1", post_id: "p1", asked_by } as never)] }));
  expect(screen.getByText(/^Goes to /)).toHaveStyle({ color: colors.mutedOnFill });
});
