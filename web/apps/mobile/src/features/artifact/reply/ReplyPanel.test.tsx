import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen } from "@testing-library/react-native";
import { uploadFiles } from "@cadenza/app-transport";
import type { Spot, ThreadView } from "@cadenza/app-transport/api";
import { pickPhotos } from "../../../native/photos";
import { aQuestion, aReply, aView, fakeClient, renderInApp } from "../../../test/artifact";
import { ReplyPanel } from "./ReplyPanel";

jest.mock("@cadenza/app-transport", () => ({ ...jest.requireActual<object>("@cadenza/app-transport"), uploadFiles: jest.fn() }));
jest.mock("../../../native/photos", () => ({ pickPhotos: jest.fn() }));

const upload = jest.mocked(uploadFiles);
const pick = jest.mocked(pickPhotos);

function setup(view: ThreadView, spot: { postId: string; spot: Spot } | null = null) {
  const client = fakeClient({ answer: () => ({ reply: "r9" }), dismiss: () => ({}), "add-reply": () => ({}) });
  const props = { onClose: jest.fn(), onPickSpot: jest.fn(), onClearSpot: jest.fn(), onSent: jest.fn() };
  return { client, props, ui: <ReplyPanel view={view} visible spot={spot} {...props} /> };
}

const btn = (name: string) => screen.getByRole("button", { name });

beforeEach(() => {
  upload.mockReset();
  upload.mockResolvedValue([]);
  pick.mockReset();
});

describe("ReplyPanel", () => {
  it("is hidden until visible", async () => {
    await renderInApp(
      <ReplyPanel
        view={aView()}
        visible={false}
        spot={null}
        onClose={jest.fn()}
        onPickSpot={jest.fn()}
        onClearSpot={jest.fn()}
        onSent={jest.fn()}
      />,
    );
    expect(screen.queryByRole("header", { name: "Reply" })).toBeNull();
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
      body: { post_id: "p1", kind: "note", text: "Ship it", verdict: undefined, spot: undefined, files: undefined },
    });
    expect(s.props.onSent).toHaveBeenCalledTimes(1);
    expect(s.props.onClearSpot).toHaveBeenCalledTimes(1);
    expect(screen.getByLabelText("Your note").props.value).toBe("");
  });
  it("Approve and Request changes send verdicts", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Approve"));
    expect(s.client.call).toHaveBeenLastCalledWith("add-reply", {
      body: expect.objectContaining({ kind: "verdict", verdict: "approve" }),
    });
    await fireEvent.press(btn("Request changes"));
    expect(s.client.call).toHaveBeenLastCalledWith("add-reply", {
      body: expect.objectContaining({ kind: "verdict", verdict: "request_changes" }),
    });
  });
  it("Pin to a spot asks to pick on the post", async () => {
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Pin to a spot"));
    expect(s.props.onPickSpot).toHaveBeenCalledWith("p1");
  });
  it("with a picked spot, describes it and sends a pinned comment there", async () => {
    const spot: Spot = { attachment: 0, line: 12, side: "new" };
    const s = setup(aView(), { postId: "p1", spot });
    await renderInApp(s.ui, s);
    expect(screen.getByText("Pinned to attachment 1 · line 12 (new)")).toBeTruthy();
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Off by one");
    await fireEvent.press(btn("Send comment"));
    expect(s.client.call).toHaveBeenCalledWith("add-reply", {
      body: { post_id: "p1", kind: "comment", text: "Off by one", verdict: undefined, spot, files: undefined },
    });
    await fireEvent.press(btn("Remove pin"));
    expect(s.props.onClearSpot).toHaveBeenCalledTimes(2);
  });
  it("adds photos and uploads them with the note", async () => {
    const photo = { data: new Blob(["img"]), name: "p.webp", type: "image/webp" };
    const ref = { sha256: "s", size: 3, type: "image/webp", name: "p.webp" };
    pick.mockResolvedValue([photo]);
    upload.mockResolvedValue([ref]);
    const s = setup(aView());
    await renderInApp(s.ui, s);
    await fireEvent.press(btn("Add photo"));
    expect(pick).toHaveBeenCalledWith("library");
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
    expect(pick).toHaveBeenCalledWith("camera");
    expect(await screen.findByText("Camera access is off")).toBeTruthy();
  });
  it("answers an open question with a choice, or dismisses it", async () => {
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
  it("shows a failed send", async () => {
    const s = setup(aView());
    s.client.call.mockRejectedValueOnce(new Error("Offline"));
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByLabelText("Your note"), "Hi");
    await fireEvent.press(btn("Send note"));
    expect(await screen.findByText("Offline")).toBeTruthy();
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
    expect(screen.getByText("Answer: Red")).toBeTruthy();
    expect(screen.getByText("Agent: On it")).toBeTruthy();
    expect(screen.getByText("Delivered to the agent")).toBeTruthy();
    expect(screen.getByText("Approved")).toBeTruthy();
    expect(screen.getByText("Not picked up yet")).toBeTruthy();
  });
  it("has no reply form before the first post", async () => {
    const s = setup(aView({ posts: [] }));
    await renderInApp(s.ui, s);
    expect(screen.queryByLabelText("Your note")).toBeNull();
    expect(screen.queryByRole("button", { name: "Approve" })).toBeNull();
  });
});
