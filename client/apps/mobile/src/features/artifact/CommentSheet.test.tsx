import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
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
    expect(screen.queryByTestId("comment-queue")).toBeNull();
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
      client.call.mockClear();
      await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
      await fireEvent.press(screen.getByTestId("comment-send"));
      await waitFor(() => expect(client.call).toHaveBeenCalled());
      expect(client.call.mock.calls).toEqual([
        ["add-reply", { body: { post_id: "p1", kind: "comment", text: "Shorter", spot: target.spot, session_id: maker.session_id } }],
      ]);
    };
    const first = await renderInApp(ui(maker), { client, shell });
    expect(screen.getByText("Goes to Claude Code on laptop")).toBeTruthy();
    await send();
    await first.unmount();
    await renderInApp(ui({ ...codex, ended: true }), { client, shell });
    expect(screen.getByText("Codex on vm-03 is gone. Send to:")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    expect(screen.getByTestId("comment-send")).toBeDisabled();
    await fireEvent.press(screen.getByRole("button", { name: "Send to Claude Code on laptop" }));
    await send();
    expect(shell.toast).toHaveBeenLastCalledWith("Comment sent to Claude Code on laptop");
  });
  it("asks again who gets the next comment, also when the agent that is gone has the same name", async () => {
    const codex = { session_id: "s_c0de", agent: "codex", machine: "vm-03", by: "setting" };
    const access = { artifact_id: "t1", rule: "agents", hidden: false, readers: 1, grants: [], editors: [codex] };
    const gone = (id: string) =>
      ({
        id,
        attachments: [],
        made_by: { kind: "agent", session_id: `s_${id}`, agent: "gemini", machine: "desk", ended: true },
      }) as unknown as PostView;
    const opts = { client: fakeClient(), shell: fakeShell() };
    const ui = (id?: string) =>
      inApp(
        <EditorsContext.Provider value={{ access, reload: () => undefined }}>
          <CommentSheet
            target={id ? { postId: id, spot: { attachment: 0, block: "x" } } : null}
            post={id ? gone(id) : undefined}
            agent="Gemini"
            onClose={jest.fn()}
            onSent={jest.fn()}
          />
        </EditorsContext.Provider>,
        opts,
      );
    const root = await render(ui("p1"));
    await fireEvent.press(screen.getByRole("button", { name: "Send to Codex on vm-03" }));
    await fireEvent.changeText(screen.getByTestId("comment-text"), "First");
    expect(screen.getByTestId("comment-send")).toBeEnabled();
    await root.rerender(ui());
    await root.rerender(ui("p2"));
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Second");
    expect(screen.getByTestId("comment-send")).toBeDisabled();
  });
});
