import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import type { PostView } from "@cadenza/app-transport/api";
import { CommentSheet } from "./CommentSheet";
import { EditorsContext } from "./Recipient";

describe("CommentSheet", () => {
  it("pins a comment on the picked block and says it went to the agent", async () => {
    const client = fakeClient({ "add-reply": () => ({ reply: "r1" }) });
    const shell = fakeShell();
    const onSent = jest.fn();
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    await renderInApp(<CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={onSent} />, { client, shell });
    expect(screen.getByText("On “Summary”. The agent reads it with this version.")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("comment-text"), " Use the new copy ");
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(onSent).toHaveBeenCalled());
    expect(client.call).toHaveBeenCalledWith("add-reply", {
      body: { post_id: "p1", kind: "comment", text: "Use the new copy", spot: target.spot },
    });
    expect(shell.toast).toHaveBeenCalledWith("Comment sent to Claude Code");
  });

  it("names the part and its page as readers see them", async () => {
    const slots = [{ name: "checks", label: "Plan / How we check", heading: "How we check" }];
    const data = { slots, pages: [{ id: "plan", title: "Plan", slots: ["checks"] }] };
    const post = { id: "p1", seq: 1, title: "", attachments: [{ index: 0, data }], created_at: 1 };
    const target = { postId: "p1", spot: { attachment: 0, block: "checks", quote: "a plan" } };
    await renderInApp(<CommentSheet target={target} post={post} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} />, {});
    expect(screen.getByText("On “How we check, page Plan”. The agent reads it with this version.")).toBeTruthy();
  });

  it("goes to the agent that made the version, and to another when that one is gone", async () => {
    const client = fakeClient({ "add-reply": () => ({ reply: "r1" }) });
    const shell = fakeShell();
    const codex = { session_id: "s_c0de", agent: "codex", machine: "vm-03" };
    const maker = { session_id: "s_ma4e", agent: "claude-code", machine: "laptop" };
    const access = {
      artifact_id: "t1",
      rule: "follow",
      hidden: false,
      readers: 0,
      grants: [],
      maker,
      editors: [{ ...maker, by: "maker" }],
    };
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    const ui = (to: object) => (
      <EditorsContext.Provider value={{ access, reload: () => undefined }}>
        <CommentSheet
          target={target}
          agent="Claude Code"
          post={{ id: "p1", attachments: [], made_by: { kind: "agent", ...to } } as unknown as PostView}
          onClose={jest.fn()}
          onSent={jest.fn()}
        />
      </EditorsContext.Provider>
    );
    const send = async () => {
      await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
      await fireEvent.press(screen.getByTestId("comment-send"));
      await waitFor(() => expect(client.call).toHaveBeenCalled());
      return (client.call.mock.lastCall?.[1] as { body: { session_id?: string } }).body.session_id;
    };
    const first = await renderInApp(ui(maker), { client, shell });
    expect(screen.getByText("Goes to Claude Code on laptop")).toBeTruthy();
    expect(await send()).toBe("s_ma4e");
    await first.unmount();
    await renderInApp(ui({ ...codex, ended: true }), { client, shell });
    expect(screen.getByText("Codex on vm-03 is gone. Send to:")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    expect(screen.getByTestId("comment-send")).toBeDisabled();
    await fireEvent.press(screen.getByRole("button", { name: "Send to Claude Code on laptop" }));
    expect(await send()).toBe("s_ma4e");
    expect(shell.toast).toHaveBeenLastCalledWith("Comment sent to Claude Code on laptop");
  });
});
