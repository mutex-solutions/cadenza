import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { CommentSheet } from "./CommentSheet";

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
});
