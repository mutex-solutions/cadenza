import { renderTrace } from "../../test/renderTrace";
import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { useState } from "react";
import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react-native";
import { aReply, aView, fakeClient, fakeShell, inApp, renderInApp } from "../../test/artifact";
import type { ArtifactAccess, PostView, ThreadView } from "@cadenza/app-transport/api";
import { textAt } from "../../test/textSize";
import { CommentSheet } from "./CommentSheet";
import { WritersContext } from "./writers";
import { EditorsContext } from "./Recipient";
import { useUnsent } from "./useWords";
import { unsent } from "../../lib/unsent";

const mockShow = jest.fn();
jest.mock("../../ui/sheetScroll", () => {
  const real = jest.requireActual<typeof import("../../ui/sheetScroll")>("../../ui/sheetScroll");
  return { ...real, useSheetScroller: (name?: string) => ({ ...real.useSheetScroller(name), show: mockShow }) };
});

describe("CommentSheet", () => {
  it.each([1, 1.35, 1.94, 3.12])("follows the comment below a previous reply (scale %s)", async (scale) => {
    textAt(scale);
    const target = { postId: "p1", label: "Findings", spot: { attachment: 0, block: "Findings" } };
    const prior = "Previous comment. ".repeat(40).trim();
    const replies = [aReply({ kind: "comment", text: prior, spot: target.spot })];
    await renderInApp(<CommentSheet target={target} replies={replies} agent="Agent" onClose={jest.fn()} onSent={jest.fn()} />, {
      client: fakeClient({}),
      shell: fakeShell(),
    });
    expect(screen.getByText(prior)).toBeTruthy();
    mockShow.mockClear();
    await fireEvent(screen.getByTestId("comment-text"), "focus");
    expect(mockShow).toHaveBeenCalledTimes(1);
    await fireEvent(screen.getByTestId("comment-text"), "contentSizeChange", { nativeEvent: {} });
    expect(mockShow).toHaveBeenCalledTimes(2);
    textAt(2);
  });

  it("posts to the people sharing a drawing without asking for an agent", async () => {
    const client = fakeClient({ "add-reply": () => ({ reply: "r1" }) });
    const shell = fakeShell();
    const file = { name: "map.excalidraw", type: "application/octet-stream", sha256: "j", size: 1, drawing: { shapes: 1 } };
    const post = { id: "p1", seq: 1, title: "Map", created_at: 1, made_by: { kind: "owner" }, attachments: [{ index: 1, file }] };
    const access = { artifact_id: "t1", rule: "owner", hidden: false, readers: 1, grants: [], editors: [] };
    await renderInApp(
      <EditorsContext.Provider value={{ access, reload: jest.fn() }}>
        <CommentSheet target={{ postId: "p1", spot: { attachment: 0 } }} post={post} agent="Agent" onClose={jest.fn()} onSent={jest.fn()} />
      </EditorsContext.Provider>,
      { client, shell },
    );
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Change this label");
    expect(screen.getByTestId("comment-send")).toBeEnabled();
    expect(screen.queryByText(/The agent reads/)).toBeNull();
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Comment added"));
  });

  it("names the owner and no agent on a page they made without one", async () => {
    const client = fakeClient({ "add-reply": () => ({ reply: "r1" }) });
    const shell = fakeShell();
    const post = { id: "p1", seq: 1, title: "Status", created_at: 1, made_by: { kind: "owner" }, attachments: [] };
    const target = { postId: "p1", label: "Summary", spot: { attachment: 0, block: "Summary" } };
    const said = [aReply({ kind: "comment", text: "Check the dates", spot: target.spot })];
    await renderInApp(
      <EditorsContext.Provider value={{ access: {} as ArtifactAccess, reload: jest.fn() }}>
        <WritersContext.Provider
          value={{ who: () => "Yuki", owner: { handle: "yuki", name: "Yuki" }, answering: "", yours: true, reader: "Yuki" } as never}
        >
          <CommentSheet target={target} post={post} replies={said} received agent="Agent" onClose={jest.fn()} onSent={jest.fn()} />
        </WritersContext.Provider>
      </EditorsContext.Provider>,
      { client, shell },
    );
    expect(screen.getByText("Check the dates")).toBeTruthy();
    expect(screen.getByText("Yuki can read your comment here.")).toBeTruthy();
    expect(screen.queryByText(/agent|picked up/i)).toBeNull();
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Friday is a holiday");
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Comment added"));
  });

  it("still says the agent reads it when an older server doesn't say who made the version", async () => {
    const post = { id: "p1", seq: 1, title: "Status", created_at: 1, attachments: [] };
    await renderInApp(
      <WritersContext.Provider value={{ who: () => "You", answering: "", yours: true }}>
        <CommentSheet target={{ postId: "p1", spot: { attachment: 0 } }} post={post} agent="Agent" onClose={jest.fn()} onSent={jest.fn()} />
      </WritersContext.Provider>,
      { client: fakeClient(), shell: fakeShell() },
    );
    expect(screen.getByText(/The agent reads it with this version\./)).toBeTruthy();
  });

  it.each([
    ["says nothing of an agent to the owner of a page they made without one", { yours: true }, false],
    ["still says the agent reads it where an agent holds the page and a person wrote the version", {}, true],
  ])("%s", async (_, writers, reads) => {
    const post = { id: "p1", seq: 1, title: "Status", created_at: 1, made_by: { kind: "owner" }, attachments: [] };
    await renderInApp(
      <EditorsContext.Provider value={{ access: {} as ArtifactAccess, reload: jest.fn() }}>
        <WritersContext.Provider value={{ who: () => "You", answering: "", ...writers }}>
          <CommentSheet
            target={{ postId: "p1", spot: { attachment: 0 } }}
            post={post}
            agent="Agent"
            onClose={jest.fn()}
            onSent={jest.fn()}
          />
        </WritersContext.Provider>
      </EditorsContext.Provider>,
      { client: fakeClient(), shell: fakeShell() },
    );
    expect(screen.queryByText(/The agent reads it with this version\./) !== null).toBe(reads);
  });

  it("draws only the draft when typing and makes no request", async () => {
    const client = fakeClient();
    const trace = renderTrace("CommentSheet", () => client.call.mock.calls.map(([name]) => name));
    await renderInApp(
      trace.wrap(<CommentSheet target={{ postId: "p1", label: "Body" }} agent="Agent" onClose={jest.fn()} onSent={jest.fn()} />),
      { client },
    );
    trace.step("comment open", 2);
    await fireEvent.changeText(screen.getByTestId("comment-text"), "A");
    expect(screen.getByTestId("comment-send")).toBeEnabled();
    trace.step("comment key", 2);
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Ab");
    trace.step("second key", 1);
  });

  it("keeps the access reminder beside Send instead of offering a queue that cannot carry artifacts", async () => {
    const client = fakeClient({ library: () => ({ items: [{ id: "prices", kind: "canvas", author: "you", title: "Price list" }] }) });
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    await renderInApp(
      <WritersContext.Provider value={{ who: () => "You", answering: "", attachTo: "t1" }}>
        <CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={jest.fn()} onQueue={jest.fn()} />
      </WritersContext.Provider>,
      { client },
    );
    await fireEvent.press(screen.getByTestId("attach-artifact"));
    await fireEvent.press(await screen.findByText("Price list"));
    expect(within(screen.getByTestId("comment-send").parent!).getByTestId("artifacts-read")).toHaveTextContent(/Every agent/);
    expect(screen.queryByTestId("comment-queue")).toBeNull();
  });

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
      body: { post_id: "p1", kind: "comment", text: "Use the new copy", spot: target.spot, send_id: expect.any(String) },
    });
    expect(shell.toast).toHaveBeenCalledWith("Comment sent to Claude Code");
    expect(screen.queryByTestId("comment-queue")).toBeNull();
  });

  it("empties the box of a comment on a part that turns out to have arrived, so Add to queue can't send it twice", async () => {
    const client = fakeClient({ "add-reply": () => Promise.reject(new PlainError("offline")) });
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    let arrive: (v: ThreadView) => void = () => undefined;
    function Live() {
      const [view, setView] = useState(aView());
      arrive = setView;
      useUnsent(view, "p1");
      return <CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={jest.fn()} onQueue={jest.fn()} />;
    }
    await renderInApp(<Live />, { client });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await fireEvent.press(screen.getByTestId("comment-send"));
    expect(await screen.findByText("Offline.")).toBeTruthy();
    const { send_id } = (client.call.mock.calls.at(-1)![1] as { body: { send_id: string } }).body;
    await act(async () => arrive(aView({ replies: [aReply({ kind: "comment", text: "Shorter", spot: target.spot, send_id })] })));
    expect(screen.getByTestId("comment-text").props.value).toBe("");
    expect(screen.queryByText("Offline.")).toBeNull();
  });

  it("leaves only once its id is on the phone, and not at all when the phone can't write it", async () => {
    let disk = "";
    let write: () => Promise<void> = async () => undefined;
    const setItemAsync = async (_: string, text: string) => {
      await write();
      disk = text;
    };
    await unsent.load({ getItemAsync: async () => null, deleteItemAsync: async () => undefined, setItemAsync }, "src1");
    const atDispatch: string[] = [];
    const client = fakeClient({
      "add-reply": () => {
        atDispatch.push(disk);
        return { reply: "r1" };
      },
    });
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    await renderInApp(<CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={jest.fn()} />, { client });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await act(() => unsent.saved("src1"));
    write = () => Promise.reject(new PlainError("full"));
    await fireEvent.press(screen.getByTestId("comment-send"));
    expect(await screen.findByText(/out of storage/)).toBeTruthy();
    expect(client.call).not.toHaveBeenCalled();
    expect(screen.getByTestId("comment-text").props.value).toBe("Shorter");
    let release = () => undefined as void;
    const held = new Promise<void>((done) => (release = done));
    write = () => held;
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter!");
    await fireEvent.press(screen.getByTestId("comment-send"));
    expect(client.call).not.toHaveBeenCalled();
    release();
    await waitFor(() => expect(atDispatch).toHaveLength(1));
    expect(atDispatch[0]).toContain("send_id");
    expect(atDispatch[0]).toContain("Shorter!");
  });

  it("keeps what you write while a comment is on its way", async () => {
    let answer: (v: unknown) => void = () => undefined;
    const client = fakeClient({ "add-reply": () => new Promise((done) => (answer = done)) });
    const onSent = jest.fn();
    const target = { postId: "p1", spot: { attachment: 0 } };
    await renderInApp(<CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={onSent} />, { client });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "First");
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(client.call).toHaveBeenCalled());
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Second");
    await act(async () => answer({ reply: "r1" }));
    await waitFor(() => expect(onSent).toHaveBeenCalled());
    expect(screen.getByTestId("comment-text").props.value).toBe("Second");
  });

  it("doesn't say a comment was sent that you took back meanwhile, and sends it as a new one", async () => {
    let answers = 0;
    const client = fakeClient({ "add-reply": () => (++answers === 1 ? { reply: "r1", taken_back: true } : { reply: "r2" }) });
    const shell = fakeShell();
    const target = { postId: "p1", spot: { attachment: 0 } };
    await renderInApp(<CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={jest.fn()} />, { client, shell });
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await fireEvent.press(screen.getByTestId("comment-send"));
    expect(await screen.findByText(/You took this comment back/)).toBeTruthy();
    expect(shell.toast).not.toHaveBeenCalled();
    await fireEvent.press(screen.getByTestId("comment-send"));
    await waitFor(() => expect(shell.toast).toHaveBeenCalled());
    const ids = client.call.mock.calls.map(([, req]) => (req as { body: { send_id: string } }).body.send_id);
    expect(ids).toHaveLength(2);
    expect(ids[1]).not.toBe(ids[0]);
  });

  it("sends a comment again under the same id after its answer was lost, and the next one under its own", async () => {
    let lost = true;
    const client = fakeClient({ "add-reply": () => (lost ? Promise.reject(new PlainError("offline")) : { reply: "r1" }) });
    const target = { postId: "p1", spot: { attachment: 0, block: "Summary" } };
    await renderInApp(<CommentSheet target={target} agent="Claude Code" onClose={jest.fn()} onSent={jest.fn()} />, { client });
    const ids: string[] = [];
    const press = async () => {
      await fireEvent.press(screen.getByTestId("comment-send"));
      ids.push((client.call.mock.calls.at(-1)![1] as { body: { send_id: string } }).body.send_id);
    };
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await press();
    expect(await screen.findByText("Offline.")).toBeTruthy();
    lost = false;
    await press();
    await waitFor(() => expect(screen.getByTestId("comment-text").props.value).toBe(""));
    await fireEvent.changeText(screen.getByTestId("comment-text"), "Shorter");
    await press();
    expect(ids[0]).toMatch(/^s_/);
    expect(ids[1]).toBe(ids[0]);
    expect(ids[2]).not.toBe(ids[0]);
  });

  it("names the part and its page as readers see them", async () => {
    const slots = [{ name: "checks", label: "Plan / How we check", heading: "How we check" }];
    const data = { slots, pages: [{ id: "plan", title: "Plan", slots: ["checks"] }] };
    const post = { id: "p1", seq: 1, title: "", attachments: [{ index: 0, data }], created_at: 1 };
    const target = { postId: "p1", spot: { attachment: 0, block: "checks", quote: "a plan" } };
    await renderInApp(<CommentSheet target={target} post={post} agent="Codex" onClose={jest.fn()} onSent={jest.fn()} />, {});
    expect(screen.getByText("On “a plan” in How we check, page Plan. The agent reads it with this version.")).toBeTruthy();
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
        [
          "add-reply",
          {
            body: {
              post_id: "p1",
              kind: "comment",
              text: "Shorter",
              spot: target.spot,
              session_id: maker.session_id,
              send_id: expect.any(String),
            },
          },
        ],
      ]);
    };
    const first = await renderInApp(ui(maker), { client, shell });
    expect(screen.getByText("Goes to Claude Code on laptop")).toBeTruthy();
    await send();
    await first.unmount();
    await renderInApp(ui({ ...codex, ended: true }), { client, shell });
    expect(screen.getByText("Codex on vm-03's session has ended. Send to:")).toBeTruthy();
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
