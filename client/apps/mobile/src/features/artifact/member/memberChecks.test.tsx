/** Somebody else's artifact when the server doesn't answer, who is in it, and what there is to read. */
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { retryDelay } from "@cadenza/app-state";
import { ApiError } from "@cadenza/app-transport";
import type { ArtifactSharing, LibraryItem, ThreadView } from "@cadenza/app-transport/api";
import { aQuestion, aReply, aView, fakeClient, fakeShell, fakeSync, renderInApp } from "../../../test/artifact";
import { libItem } from "../../../test/library";
import { downloadToShare, openLocalFile } from "../../../native/shareFile";
import { textAt } from "../../../test/textSize";
import { ArtifactScreen } from "../ArtifactScreen";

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
jest.mock("../../../native/shareFile", () => ({
  shareFile: jest.fn(),
  downloadToShare: jest.fn(async (_url: string, name: string) => `file:///cache/${name}`),
  openLocalFile: jest.fn(async () => undefined),
}));
jest.mock("../../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

beforeEach(() => textAt(1));

const long = { id: "o_long", handle: "long", name: "Long", server: "cz.test" };
const thu = { id: "", handle: "thu", name: "Thu", server: "cz.test" };
const row = (role: string): LibraryItem =>
  libItem("t1", { author: "shared", role, from: long, machine: "", groups: { client: "shared", author: "shared" } });
const sharing = (role: string, people: unknown[] = []): ArtifactSharing => ({
  role,
  owner: long,
  people: people as never,
  links: [],
  copies: [],
});
const PDF = { sha256: "b".repeat(64), name: "offer.pdf", type: "application/pdf", size: 9 };
const down = () => Promise.reject(new ApiError("unavailable", "Can't reach the server", 0));

const viewerFrames = () => act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));

async function show(o: { listed?: boolean; own?: boolean; view?: ThreadView; answers?: Record<string, (o: unknown) => unknown> } = {}) {
  const { listed = true, view = aView({ questions: [aQuestion({ id: "q1", post_id: "p1" })] }) } = o;
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    version: () => ({ server: "0.3.10", features: ["questions", "share", "put-back"] }),
    sharing: () => sharing("view"),
    ...o.answers,
  });
  const sync = fakeSync({ t1: view });
  if (o.own) sync.getState().inbox = [view.thread];
  const shell = fakeShell();
  Object.assign(shell.sources, { conns: { src1: { client, sync, source: { id: "src1", name: "Home" } } } });
  const libs = { libs: listed ? [{ source: { id: "src1", name: "Home" }, items: [row("view")] }] : [] };
  (shell.sources.library as { getState: () => unknown }).getState = () => libs;
  const files = {
    get: jest.fn(async (_sha: string, _hints?: object) => "https://files.test/x"),
    keep: jest.fn(async (_: object) => undefined),
  };
  await renderInApp(<ArtifactScreen id="t1" sourceName="Home" bar={{ onBack: jest.fn() }} />, { client, sync, shell, files });
  await viewerFrames();
  const tell = (e: object) => act(async () => sync.onChange.mock.calls.forEach(([f]) => f(e as never)));
  return { client, sync, files, tell };
}
const menu = async () => {
  await fireEvent.press(screen.getByTestId("artifact-more"));
  return screen.getAllByRole("menuitem").map((m) => (m.props.accessibilityLabel as string).split(",")[0]);
};

describe("somebody else's artifact while the server doesn't answer", () => {
  it("stays theirs when the library lists it and the server's version can't be asked", async () => {
    await show({ answers: { version: down, sharing: down } });
    expect(screen.queryByTestId("member-line")).not.toBeNull();
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    expect(await menu()).toEqual(["Who can see it", "Star", "Leave"]);
  });

  it("offers nothing of the owner's when the server couldn't say whose it is", async () => {
    await show({ listed: false, answers: { sharing: () => Promise.reject(new ApiError("internal", "Broken", 503)) } });
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    expect(await menu()).toEqual(["Star"]);
  });

  it("offers no form while the server hasn't said yet, and the forms once it says you can edit", async () => {
    let say = (_: ArtifactSharing) => {};
    await show({ listed: false, answers: { sharing: () => new Promise((r) => (say = r)) } });
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    expect(screen.queryByTestId("webview")).toBeNull();
    // Without a word it looked like an empty artifact.
    expect(screen.getByText("Loading…")).toBeTruthy();
    await act(async () => say(sharing("edit")));
    await viewerFrames();
    expect(screen.getByRole("radio", { name: "1. Red" })).toBeTruthy();
    expect(await screen.findByTestId("webview")).toBeTruthy();
  });

  it("is there to read when nobody can say whose it is, and is not called yours", async () => {
    const view = aView({ questions: [aQuestion({ id: "q1", post_id: "p1" })] });
    Object.assign(view.posts[0]!, { made_by: { kind: "owner" } });
    view.posts[0]!.attachments = [{ id: "at1", kind: "file", title: "Plan", file: { ...PDF, name: "plan.pdf" } } as never];
    const s = await show({ listed: false, view, answers: { version: down } });
    expect(screen.getByTestId("webview")).toBeTruthy();
    expect(screen.queryByTestId("read-more")).toBeNull();
    expect(screen.getByTestId("read-card")).toHaveTextContent(/Not answered yet/);
    expect(screen.queryByText("By you")).toBeNull();
    expect(screen.queryByRole("radio", { name: "1. Red" })).toBeNull();
    // Through the artifact, which the server also lets its owner do.
    expect(s.files.keep).toHaveBeenLastCalledWith({ [PDF.sha256]: expect.objectContaining({ of: "t1" }) });
    expect(await menu()).toEqual(["Star"]);
  });

  it("asks again by itself until the server answers", async () => {
    const later = jest.spyOn(globalThis, "setTimeout");
    let broken = true;
    const answer = () => (broken ? Promise.reject(new ApiError("internal", "Broken", 503)) : sharing("view"));
    await show({ listed: false, answers: { sharing: answer } });
    const again = later.mock.calls.find(([, ms]) => ms === retryDelay(0))?.[0];
    later.mockRestore();
    expect(screen.queryByTestId("member-line")).toBeNull();
    broken = false;
    await act(async () => again?.());
    expect(screen.getByTestId("member-line")).toHaveAccessibleName("Long's, you can view");
  });

  it("keeps what you may do when a later ask fails", async () => {
    let ok = true;
    const s = await show({ listed: false, answers: { sharing: () => (ok ? sharing("view") : down()) } });
    ok = false;
    await s.tell(undefined as never);
    expect(screen.getByTestId("member-line")).toHaveAccessibleName("Long's, you can view");
    expect(await menu()).toEqual(["Who can see it", "Star", "Leave"]);
  });
});

it("is yours to answer without the server when the phone's own list has it", async () => {
  await show({ listed: false, own: true, answers: { version: down } });
  expect(screen.getByRole("radio", { name: "1. Red" })).toBeTruthy();
  expect(await menu()).toEqual(expect.arrayContaining(["Reply", "Share", "Archive"]));
});

describe("who can see it", () => {
  it("shows who came in since the page was opened", async () => {
    let people: unknown[] = [];
    await show({ answers: { sharing: () => sharing("view", people) } });
    people = [{ person: thu, role: "view", state: "in" }];
    await fireEvent.press(screen.getByTestId("member-line"));
    await act(async () => undefined);
    expect(screen.queryByText("@thu")).not.toBeNull();
  });

  it("says why when the server doesn't tell", async () => {
    let down = true;
    await show({
      answers: {
        sharing: () =>
          down ? Promise.reject(new ApiError("internal", "Broken", 503)) : sharing("view", [{ person: thu, role: "view", state: "in" }]),
      },
    });
    await fireEvent.press(screen.getByTestId("member-line"));
    await act(async () => undefined);
    expect(screen.getByText("Owner")).toBeTruthy();
    expect(screen.getByText(/Broken/)).toHaveStyle({ paddingHorizontal: 16 });
    down = false;
    await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
    expect(await screen.findByText("@thu")).toBeTruthy();
    expect(screen.queryByText(/Broken/)).toBeNull();
  });
});

describe("a question you can only read", () => {
  it("says what the agent recommends, and why", async () => {
    const q = aQuestion({ id: "q1", post_id: "p1", recommend: "Red", reason: "Easier on the eyes" });
    await show({ view: aView({ questions: [q] }) });
    expect(screen.queryByTestId("read-more")).toBeNull();
    const card = screen.getByTestId("read-card");
    expect(card).toHaveTextContent(/Recommended.*Easier on the eyes/);
    // The question carries the weight; that nobody answered is a small line beside the time.
    expect(screen.getByText(/^Not answered yet · /)).toHaveStyle({ fontSize: 13 });
    expect(screen.getByText("Which colour?")).toHaveStyle({ fontSize: 15, fontWeight: "600" });
    expect(screen.getByText("Red")).toBeTruthy();
  });
});

describe("what was said about it", () => {
  it("is there to read where you can only view, also a note about the whole of it", async () => {
    await show({ view: aView({ replies: [aReply({ id: "r1", text: "Read this note" })] }) });
    expect(screen.queryByText("Read this note")).toBeNull();
    expect(await menu()).toEqual(["Comments and answers", "Who can see it", "Star", "Leave"]);
    await fireEvent.press(screen.getByTestId("menu-said"));
    expect(screen.getByText("Read this note")).toBeTruthy();
    expect(screen.queryByTestId("reply-text")).toBeNull();
    expect(screen.queryByRole("button", { name: "Send" })).toBeNull();
  });

  it.each(["view", "edit"])("opens the files of an answer through the artifact (can %s)", async (role) => {
    const questions = [aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false })];
    const answer = aReply({ id: "r1", kind: "answer", question: "q1", choice: "Red", text: "", files: [PDF] as never });
    const s = await show({ view: aView({ questions, replies: [answer] }), answers: { sharing: () => sharing(role) } });
    expect(screen.queryByTestId("read-more")).toBeNull();
    expect(screen.getByTestId("read-card")).toHaveTextContent(/Long answered Red/);
    await fireEvent.press(screen.getByRole("button", { name: "Open offer.pdf" }));
    await waitFor(() => expect(openLocalFile).toHaveBeenLastCalledWith("file:///cache/offer.pdf", "offer.pdf", "application/pdf"));
    expect(s.files.get).toHaveBeenLastCalledWith(PDF.sha256, { [PDF.sha256]: expect.objectContaining({ of: "t1", name: "offer.pdf" }) });
  });

  it("says so when a file can't be opened", async () => {
    jest.mocked(downloadToShare).mockRejectedValueOnce(new Error("offline"));
    await show({ view: aView({ replies: [aReply({ id: "r1", text: "See this", files: [PDF] as never })] }) });
    await menu();
    await fireEvent.press(screen.getByTestId("menu-said"));
    await fireEvent.press(screen.getByRole("button", { name: "Open offer.pdf" }));
    expect(await screen.findByText("offer.pdf can't be opened right now. Try again later.")).toBeTruthy();
  });
});
