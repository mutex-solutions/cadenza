/** Somebody else's artifact, opened to you itself, on the artifact screen. */
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../../test/a11y";
import { anAccessRequest, aQuestion, aReply, aThread, aView } from "../../../test/artifact";
import { libItem } from "../../../test/library";
import { textAt } from "../../../test/textSize";
import { sharing, show, thu } from "../../../test/memberArtifact";

jest.mock("../../../../modules/cadenza-sideways", () => ({
  SidewaysArea: jest.requireActual<typeof import("react-native")>("react-native").View,
}));
jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  function WebView(props: { ref?: unknown }) {
    React.useImperativeHandle(props.ref as never, () => ({ injectJavaScript: () => undefined }));
    return React.createElement(View, { ...props, ref: undefined, testID: "webview" });
  }
  return { WebView };
});
jest.mock("../../../native/shareFile", () => ({ shareFile: jest.fn(), downloadToShare: jest.fn() }));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

beforeEach(() => textAt(1));

const FILE = "a".repeat(64);
const menu = async () => {
  await fireEvent.press(screen.getByTestId("artifact-more"));
  return screen.getAllByRole("menuitem").map((m) => (m.props.accessibilityLabel as string).split(",")[0]);
};

describe("somebody else's artifact", () => {
  const features = ["share", "member-agents"];
  it("keeps a reader's agents switched off when the next read fails", async () => {
    let off = false;
    const { client } = await show({
      role: "view",
      features,
      answers: {
        sharing: () => {
          if (off) throw new ApiError("not_found", "Not available", 404);
          return sharing("view");
        },
        "member-agents-set": () => {
          off = true;
        },
      },
    });
    await fireEvent.press(screen.getByTestId("member-line"));
    const toggle = screen.getByRole("switch", { name: /Your agents can open this/ });
    expect(toggle).toBeChecked();
    await fireEvent.press(toggle);
    expect(client.call).toHaveBeenCalledWith("member-agents-set", { params: { id: "t1" }, body: { on: false } });
    await waitFor(() => expect(screen.getByRole("switch")).not.toBeChecked());
  });

  it.each(["view", "edit"])("does not offer public publishing on a member's read request (%s)", async (role) => {
    await show({
      role,
      features: [...features, "agent-publishing"],
      answers: {
        "access-requests": () => ({ requests: [anAccessRequest()] }),
        "agent-publishing": () => ({ on: true, hosts: [] }),
      },
    });
    expect(screen.getByRole("button", { name: "Allow on m1" })).toBeTruthy();
    expect(screen.queryByTestId("also-links")).toBeNull();
  });

  it("lets a reader allow their own agent", async () => {
    let requested = false;
    const { client, tell } = await show({
      role: "view",
      features,
      answers: { "access-requests": () => ({ requests: requested ? [anAccessRequest()] : [] }), "access-request-decide": () => ({}) },
    });
    requested = true;
    await tell({ kind: "access.requested", thread: "t1", at: 2, seq: 2 });
    expect(screen.getByText("It can't see the contents until you allow.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: "Allow on m1" }));
    expect(client.call).toHaveBeenCalledWith("access-request-decide", { params: { id: "ar1" }, body: { decision: "allow" } });
  });

  it("tells the owner when there is nothing in Trace yet", async () => {
    await show({ role: "owner", features, row: libItem("t1"), answers: { trace: () => ({ lines: [] }) } });
    await menu();
    await fireEvent.press(screen.getByText("Trace"));
    expect(await screen.findByText(/Nothing yet/)).toBeTruthy();
    expect(screen.queryByText("Loading…")).toBeNull();
  });

  it("shows the owner whose agent opened it", async () => {
    let earlier = false;
    const { client } = await show({
      role: "owner",
      features,
      row: libItem("t1"),
      answers: {
        trace: () =>
          earlier
            ? { lines: [{ seq: 1, at: 1, by_kind: "person", person: thu, action: "person_joined" }] }
            : { lines: [{ seq: 2, at: 2, by_kind: "agent", person: thu, agent: "Codex", action: "opened" }], next: 2 },
      },
    });
    await menu();
    await fireEvent.press(screen.getByText("Trace"));
    const opened = /Codex.*agent of Thu.*opened it/;
    expect(await screen.findByText(opened)).toBeTruthy();
    earlier = true;
    await fireEvent.press(screen.getByText("Show earlier"));
    expect(await screen.findByText("Thu accepted")).toBeTruthy();
    expect(client.call).toHaveBeenCalledWith("trace", { params: { id: "t1" }, query: { before: 2 } });
    expect(screen.getByText(opened)).toBeTruthy();
    expect(screen.queryByText("Show earlier")).toBeNull();
  });

  it("says whose it is and what you may do, not whose machine it is from", async () => {
    await show();
    expect(screen.getByTestId("member-line")).toHaveTextContent("Long's · you can edit · 2 people");
    expect(screen.getByText(/2 people/).props.children).toContain(" ·\u00a02\u00a0people");
    expect(screen.getByText("Home · Shared with you")).toBeTruthy();
    expect(screen.queryByText(/laptop/)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says on your own that Only you means the agents once people are in, and how many can open it", async () => {
    const mine = { ...sharing("owner"), people: [{ person: thu, role: "view", state: "invited" } as never] };
    const own = libItem("t1", { access: { mode: "owner", grants: 0 } } as Partial<LibraryItem>);
    const s = await show({ answers: { sharing: () => mine }, row: own });
    expect(screen.queryByTestId("artifact-who")).toBeNull();
    mine.people = [{ person: thu, role: "view", state: "in" } as never];
    await s.tell({ kind: "sharing.changed", thread: "t1", at: 1, seq: 1 });
    expect(screen.getByTestId("artifact-who")).toHaveTextContent("Agents: Only you · 2 people");
    expect(screen.queryByTestId("member-line")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says that the app needs an update when others wrote in it, not that it was closed", async () => {
    const old = new ApiError("conflict", "update the app to open this", 409, "it opens in the browser", undefined, {
      reason: "needs_update",
    });
    const s = await show();
    const state = s.sync.getState() as { threads: object; unavailable: Record<string, ApiError> };
    state.threads = {};
    state.unavailable = { t1: old };
    await s.tell({ kind: "shared.changed", ref: "t1", at: 2, seq: 2 });
    await s.again();
    expect(screen.getByText("Update the app to open this. It opens in the browser.")).toBeTruthy();
    expect(screen.queryByTestId("artifact-closed")).toBeNull();
  });

  it("shortens only a long name in its top line", async () => {
    await show();
    expect(screen.getByTestId("member-name")).toHaveProp("numberOfLines", 1);
    expect(screen.getByText("· you can edit · 2 people")).toHaveStyle({ flexShrink: 0 });
  });

  describe("with large text", () => {
    beforeEach(() => textAt(2));
    it("has what you may do on a line of its own, without the dot", async () => {
      await show();
      expect(screen.getByText("you can edit · 2 people")).toBeTruthy();
      await fireEvent.press(screen.getByTestId("member-line"));
      expect(screen.getByText("Owner")).toBeTruthy();
      expect(screen.getByText("Can view")).toBeTruthy();
    });
  });

  it("asks for its files through it, also when the library doesn't list it", async () => {
    const view = aView();
    view.posts[0]!.attachments = [
      { id: "at1", kind: "file", title: "Plan", file: { sha256: FILE, name: "plan.png", type: "image/png", size: 4 } } as never,
    ];
    const { files } = await show({ view, listed: false });
    await waitFor(() => expect(files.keep).toHaveBeenLastCalledWith({ [FILE]: expect.objectContaining({ of: "t1" }) }));
    expect(files.keep).not.toHaveBeenCalledWith({ [FILE]: expect.not.objectContaining({ of: "t1" }) });
  });

  it("offers in its menu only what is yours to do", async () => {
    await show();
    expect(await menu()).toEqual(["Reply", "Who can see it", "Star", "Leave"]);
  });

  it("offers no Reply where you can only view, and nothing to answer", async () => {
    await show({ role: "view" });
    expect(screen.getByTestId("member-line")).toHaveTextContent("Long's · you can view · 2 people");
    const cards = screen.getAllByTestId("read-card");
    expect(cards).toHaveLength(2);
    expect(cards[0]).toHaveTextContent(/Which colour\?.*Red.*Blue.*Not answered yet/);
    expect(screen.queryByTestId("read-more")).toBeNull();
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    expect(screen.queryByTestId("question-bar")).toBeNull();
    expect(await menu()).toEqual(["Comments and answers", "Who can see it", "Star", "Leave"]);
  });

  it("lets you answer what is open when you can edit, and says an answer without calling it yours", async () => {
    await show();
    expect(screen.getByRole("radio", { name: "1. Red" })).toBeTruthy();
    expect(screen.getAllByTestId("read-card")).toHaveLength(1);
    expect(screen.getByTestId("read-card")).toHaveTextContent(/Long answered 8080/);
    expect(screen.queryByText(/You answered/)).toBeNull();
    expect(screen.queryByTestId("answer-again")).toBeNull();
  });

  it("shows up to three questions without needing to unfold them", async () => {
    const questions = [1, 2, 3].map((n) => aQuestion({ id: `q${n}`, post_id: "p1" }));
    await show({ role: "view", view: aView({ questions }) });
    expect(screen.getAllByTestId("read-card")).toHaveLength(3);
    expect(screen.queryByTestId("read-more")).toBeNull();
  });

  it("lets editors unfold a long group of answers from others", async () => {
    const ids = [1, 2, 3, 4, 5];
    const questions = ids.map((n) => aQuestion({ id: `q${n}`, post_id: "p1", status: "answered", waiting: false }));
    const replies = ids.map((n) => aReply({ id: `r${n}`, kind: "answer", question: `q${n}`, choice: "Red", text: "" }));
    await show({ view: aView({ questions, replies }) });
    expect(screen.queryAllByTestId("read-card")).toHaveLength(0);
    await fireEvent.press(screen.getByText("Show all 5 questions"));
    expect(screen.getAllByTestId("read-card")).toHaveLength(5);
  });

  it("keeps a long group in one line until the reader asks for all of it", async () => {
    const questions = [1, 2, 3, 4, 5].map((n) => aQuestion({ id: `q${n}`, post_id: "p1", text_html: `<p>Question ${n}</p>` }));
    await show({ role: "view", view: aView({ questions }) });
    expect(screen.queryAllByTestId("read-card")).toHaveLength(0);
    await fireEvent.press(screen.getByText("Show all 5 questions"));
    expect(screen.getAllByTestId("read-card")).toHaveLength(5);
    await fireEvent.press(screen.getByText("Hide 5 questions"));
    expect(screen.queryAllByTestId("read-card")).toHaveLength(0);
  });

  it("shows the counts on the answer and the comment, never the artifact IDs", async () => {
    const comment = aReply({ id: "r2", post: "p1", kind: "note", text: "Look here", artifacts: ["private-id", "t3"] });
    const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
    const answer = aReply({ id: "r1", kind: "answer", question: "q1", choice: "8080", text: "", artifacts: ["private-id"] });
    const view = aView({ questions: [q], replies: [answer, comment] });
    await show({ role: "edit", view });
    expect(screen.getByTestId("read-card")).toHaveTextContent(/8080 · 1 artifact/);
    await fireEvent.press(screen.getByTestId("artifact-more"));
    await fireEvent.press(screen.getByRole("menuitem", { name: /^Reply/ }));
    expect(screen.getByText("Look here")).toBeTruthy();
    expect(screen.getByText("2 artifacts")).toBeTruthy();
    expect(screen.queryByText(/private-id/)).toBeNull();
  });

  it("says once whose it is, and offers no way back to an older version", async () => {
    const post = (n: number) => ({ ...aView().posts[0]!, id: `p${n}`, seq: n, title: "", made_by: { kind: "owner" } as never });
    await show({ role: "view", view: aView({ posts: [post(1), post(2)] }) });
    expect(screen.getByTestId("member-name")).toHaveTextContent("Long's");
    expect(screen.queryByTestId("artifact-made-by")).toBeNull();
    await fireEvent.press(screen.getAllByRole("tab")[0]!);
    expect(screen.getByTestId("older-version")).toBeTruthy();
    expect(screen.queryByTestId("put-back")).toBeNull();
  });

  it("leaves to its owner that they archived or unpublished it", async () => {
    await show({ view: aView({ thread: aThread({ status: "archived", unpublished: true }) }) });
    expect(screen.queryByTestId("artifact-archived")).toBeNull();
    expect(screen.queryByTestId("artifact-unpublished")).toBeNull();
  });

  it("shows who is in it, and leaves", async () => {
    const s = await show({ answers: { "shared-leave": () => ({}) } });
    await fireEvent.press(screen.getByTestId("member-line"));
    expect(screen.getByText("@thu")).toHaveProp("numberOfLines", 1);
    expect(screen.queryByRole("switch")).toBeNull();
    expect(screen.getByText("@thu")).toBeTruthy();
    expect(screen.getByText("Owner")).toBeTruthy();
    // On a 2x Android screen a word that may break was cut: "Can view" read "Can".
    expect(screen.getByText("Can view").props.numberOfLines).toBe(1);
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByTestId("people-leave"));
    expect(s.client.call).not.toHaveBeenCalledWith("shared-leave", expect.anything());
    await fireEvent.press(screen.getByTestId("confirm-action"));
    await waitFor(() => expect(s.onBack).toHaveBeenCalled());
    expect(s.client.call).toHaveBeenCalledWith("shared-leave", { params: { id: "t1" } });
    expect(s.shell.toast).toHaveBeenCalledWith("You left “Login redesign”");
  });

  it("follows what you may do while it is open", async () => {
    let role = "edit";
    const s = await show({ answers: { sharing: () => sharing(role) } });
    role = "view";
    await s.tell({ kind: "shared.changed", ref: "another", at: 1, seq: 1 });
    expect(screen.getByTestId("member-line")).toHaveTextContent("Long's · you can edit · 2 people");
    await s.tell({ kind: "shared.changed", ref: "t1", at: 2, seq: 2 });
    expect(screen.getByTestId("member-line")).toHaveTextContent("Long's · you can view · 2 people");
  });

  it("explains a missing artifact even when its old library row is gone", async () => {
    const gone = new ApiError("not_found", "Artifact not found", 404);
    const s = await show({ listed: false, answers: { sharing: () => Promise.reject(gone) } });
    const state = s.sync.getState();
    delete state.threads.t1;
    state.unavailable.t1 = gone;
    await s.again();
    expect(screen.getByText(/deleted or is no longer shared with you/)).toBeTruthy();
  });

  it("says whose it was once it is closed to you", async () => {
    let closed = false;
    const gone = new ApiError("not_found", "No such artifact", 404);
    const s = await show({ answers: { sharing: () => (closed ? Promise.reject(gone) : sharing("edit")) } });
    closed = true;
    const state = s.sync.getState();
    delete state.threads.t1;
    state.unavailable.t1 = gone;
    await s.tell({ kind: "shared.changed", ref: "t1", at: 2, seq: 2 });
    await s.again();
    expect(screen.getByRole("header", { name: "This isn't shared with you any more" })).toBeTruthy();
    expect(screen.getByText(/^It was deleted, or Long no longer shares it with you\./)).toBeTruthy();
    expect(screen.queryByText(/No such artifact/)).toBeNull();
  });
});

describe("your own artifact", () => {
  it("offers all of it where the server names sharing", async () => {
    await show({ role: "owner", listed: false });
    expect(screen.queryByTestId("member-line")).toBeNull();
    expect(await menu()).toEqual(expect.arrayContaining(["Reply", "Share", "Who can read this", "Archive"]));
  });
  it("asks an older server nothing about sharing", async () => {
    const s = await show({ listed: false, features: ["questions"] });
    expect(s.client.call).not.toHaveBeenCalledWith("sharing", expect.anything());
    expect(screen.queryByTestId("member-line")).toBeNull();
    expect(screen.getByTestId("webview")).toBeTruthy();
    expect(await menu()).toContain("Share");
  });
});
