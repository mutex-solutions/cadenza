// The comment button at each part of an artifact on the phone: what the page is told, and the sheet a tap opens.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import type { ReplyView, ThreadView } from "@cadenza/app-transport/api";
import type { HostComments } from "../../lib/hostComments";
import { aReply, aThread, aView, renderInApp } from "../../test/artifact";
import { openArtifact, pageSays } from "../../test/openArtifact";
import { CommentSheet } from "./CommentSheet";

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
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));
const mockKept: Record<string, string> = {};
jest.mock("../../native/secureStore", () => ({
  secureStore: {
    getItemAsync: async (k: string) => mockKept[k] ?? null,
    setItemAsync: async (k: string, v: string) => void (mockKept[k] = v),
    deleteItemAsync: async (k: string) => void delete mockKept[k],
  },
}));

const slots = [
  { name: "sum", block: "text", label: "Summary" },
  { name: "after", block: "image", label: "After" },
];
const work = (replies: ReplyView[] = [], over: Partial<ThreadView> = {}) => {
  const view = aView({ replies, ...over });
  return { ...view, posts: view.posts.map((p) => ({ ...p, attachments: [{ index: 0, data: { slots } }] })) } as ThreadView;
};
const said = (id: string, block: string, text: string) => aReply({ id, kind: "comment", text, spot: { attachment: 0, block } });

/** What the page heard last of its buttons, and whether that came before the post was drawn. */
const calls = (fn: string) => mockInject.mock.calls.map(([js]) => js).filter((js) => js.includes(`__cz.${fn}(`));
const buttons = () => {
  const js = calls("comments").at(-1);
  return js && (JSON.parse(/comments\((.*)\);true;$/.exec(js)![1]!) as HostComments);
};
const tapped = (label: string, spot?: object) => pageSays({ type: "comment", postId: "p1", label, ...(spot ? { spot } : {}) });

beforeEach(() => {
  mockInject.mockReset();
  for (const k of Object.keys(mockKept)) delete mockKept[k];
});

describe("the comment button of a part", () => {
  it("is asked for before the post is drawn, with what the headings of the text have", async () => {
    await openArtifact(work([aReply({ id: "n", kind: "note", text: "On “Checks”: too few" })]));
    await pageSays({ type: "ready" });
    expect(buttons()).toMatchObject({ postId: "p1", write: true, counts: { Checks: 1 } });
    const all = mockInject.mock.calls.map(([js]) => js);
    expect(all.findIndex((js) => js.includes("__cz.comments("))).toBeLessThan(all.findIndex((js) => js.includes("__cz.render(")));
  });

  it("opens the comments of that part with the field, and sends one on it", async () => {
    const { client } = await openArtifact(work([said("r1", "sum", "Which two?"), said("r2", "after", "Too low")]), {
      "add-reply": () => ({ reply: "r3" }),
    });
    await pageSays({ type: "ready" });
    await tapped("Summary", { attachment: 0, block: "sum" });
    const sheet = within(screen.getByTestId("comment-sheet"));
    expect(sheet.getByRole("header", { name: "Summary" })).toBeTruthy();
    expect(sheet.getByText("Which two?")).toBeTruthy();
    expect(sheet.queryByText("Too low")).toBeNull();
    expect(sheet.queryByTestId("comment-point")).toBeNull();
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Name them");
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() =>
      expect(client.call).toHaveBeenCalledWith("add-reply", {
        body: expect.objectContaining({ kind: "comment", text: "Name them", spot: { attachment: 0, block: "sum" } }),
      }),
    );
  });

  it("lets you point at a spot of a picture, and keeps your words", async () => {
    await openArtifact(work());
    await pageSays({ type: "ready" });
    await tapped("After", { attachment: 0, block: "after" });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "This label");
    await fireEvent.press(screen.getByTestId("comment-point"));
    expect(calls("pick").at(-1)).toContain('pick("p1")');
    await pageSays({ type: "spot", postId: "p1", spot: { attachment: 0, block: "after", x: 0.5, y: 0.5 } });
    expect(screen.getByTestId("comment-text").props.value).toBe("This label");
  });

  it("takes your words along when the spot is on another picture", async () => {
    await openArtifact(work());
    await pageSays({ type: "ready" });
    await tapped("After", { attachment: 0, block: "after" });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "This label");
    await fireEvent.press(screen.getByTestId("comment-point"));
    await pageSays({ type: "spot", postId: "p1", spot: { attachment: 0, block: "before", x: 0.5, y: 0.5 } });
    expect(screen.getByTestId("comment-text").props.value).toBe("This label");
    await tapped("After", { attachment: 0, block: "after" });
    expect(screen.getByTestId("comment-text").props.value).toBe("");
  });

  it("names a heading of the text in the comment, which the server knows no part for", async () => {
    const { client } = await openArtifact(work([aReply({ id: "n", kind: "note", text: "On “Checks”: too few" })]), {
      "add-reply": () => ({ reply: "r3" }),
    });
    await pageSays({ type: "ready" });
    await tapped("Checks");
    const sheet = within(screen.getByTestId("comment-sheet"));
    expect(sheet.getByText("too few")).toBeTruthy();
    expect(sheet.getByText("The agent reads it with this version.")).toBeTruthy();
    expect(sheet.queryByText("Note")).toBeNull();
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Add one");
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("add-reply", expect.anything()));
    const { body } = client.call.mock.calls.find(([n]) => n === "add-reply")![1] as { body: object };
    expect(body).toMatchObject({ kind: "note", text: "On “Checks”: Add one" });
    expect(body).not.toHaveProperty("spot");
    // Sent: a new comment there starts empty.
    await tapped("Checks");
    expect(screen.getByTestId("comment-text").props.value).toBe("");
  });

  it("is not there on your own work, or on a copy", async () => {
    await openArtifact(work([], { thread: aThread({ kind: "canvas" }) }));
    await pageSays({ type: "ready" });
    expect(calls("render")).toHaveLength(1);
    expect(buttons()).toBeUndefined();
  });

  it("is not there on a copy", async () => {
    await openArtifact(work([], { origin: { sender: "Lan", fingerprint: "f", title: "x", version: 1, opened_at: 1 } }));
    await pageSays({ type: "ready" });
    expect(calls("render")).toHaveLength(1);
    expect(buttons()).toBeUndefined();
    // Nor in the menu: nobody would read it.
    await fireEvent.press(screen.getByTestId("artifact-more"));
    expect(screen.getByTestId("menu-share")).toBeTruthy();
    expect(screen.queryByTestId("menu-comment")).toBeNull();
    expect(screen.queryByText("Reply")).toBeNull();
  });
});

describe("the hint", () => {
  it("shows once, until a button is tapped", async () => {
    await openArtifact(work());
    await pageSays({ type: "ready" });
    expect(buttons()).toMatchObject({ hint: true });
    expect(mockKept["cadenza.comment-hint"]).toBe("seen");
    await tapped("Summary", { attachment: 0, block: "sum" });
    expect(buttons()).toMatchObject({ hint: false });
    expect(calls("render")).toHaveLength(1);
  });

  it("does not show on the next visit, and waits for an artifact that can be commented on", async () => {
    mockKept["cadenza.comment-hint"] = "seen";
    await openArtifact(work());
    await pageSays({ type: "ready" });
    expect(buttons()).toMatchObject({ hint: false });
  });

  it("is not used up by your own work", async () => {
    await openArtifact(work([], { thread: aThread({ kind: "canvas" }) }));
    await pageSays({ type: "ready" });
    expect(mockKept["cadenza.comment-hint"]).toBeUndefined();
  });
});

it("shows the comments without a field to someone who can only read", async () => {
  const target = { postId: "p1", label: "Summary", spot: { attachment: 0, block: "sum" } };
  const replies = [said("r1", "sum", "Which two?")].map((r) => ({ ...r, post: "p1" }));
  await renderInApp(<CommentSheet target={target} agent="Codex" replies={replies} readOnly onClose={jest.fn()} onSent={jest.fn()} />);
  expect(screen.getByText("Which two?")).toBeTruthy();
  expect(screen.queryByTestId("comment-text")).toBeNull();
  expect(screen.queryByTestId("comment-send")).toBeNull();
});

it("offers no pointing at a spot while the picture is open under it: the page is behind the picture", async () => {
  const target = { postId: "p1", spot: { attachment: 0, block: "after", x: 0.5, y: 0.5 } };
  const post = work().posts[0];
  const props = { target, post, agent: "Codex", onPoint: jest.fn(), onClose: jest.fn(), onSent: jest.fn() };
  const over = await renderInApp(<CommentSheet {...props} overPicture />);
  expect(screen.getByTestId("comment-text")).toBeTruthy();
  expect(screen.queryByTestId("comment-point")).toBeNull();
  await over.unmount();
  await renderInApp(<CommentSheet {...props} />);
  expect(screen.getByTestId("comment-point")).toBeTruthy();
});
