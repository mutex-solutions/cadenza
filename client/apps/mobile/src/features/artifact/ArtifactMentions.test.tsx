// Mentions on the artifact screen: the owner's questions, who a name is, and what lights up.
import { expect, it, jest } from "@jest/globals";
import type { ReactElement } from "react";
import { act, fireEvent, screen, within } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { ThreadView } from "@cadenza/app-transport/api";
import { aQuestion, aReply, aView, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { ArtifactScreen } from "./ArtifactScreen";

jest.mock("../../../modules/cadenza-sideways", () => ({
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
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const bar = { onBack: jest.fn() };
const on = (view: ThreadView) => ({ sync: fakeSync({ t1: view }), shell: fakeShell() });

/** Renders, then lets the viewer mount (it waits two frames) so React sees every update. */
async function show(ui: ReactElement, s: Parameters<typeof renderInApp>[1]) {
  await renderInApp(ui, s);
  await act(() => new Promise<void>((done) => requestAnimationFrame(() => requestAnimationFrame(() => done()))));
}

function mentioned(role = "owner", older = false, features = ["share"], own = false) {
  const person = { id: "p2", handle: "mai", name: "Mai Tran", server: "cz.test" };
  const item = {
    person: { ...person, id: "p3", handle: "lan", name: "Lan" },
    by_kind: own ? "owner" : "agent",
    remember: !own,
    level: own ? undefined : "edit",
    by_id: "s1",
    place: "p1",
    excerpt: "Ask @lan to check.",
  };
  let decided = false;
  const client = fakeClient({
    version: () => ({ features }),
    sharing: () => ({
      role,
      owner: { ...person, id: "p1", handle: "long" },
      people: [{ person, role: "view", state: "in" }],
      links: [],
      copies: [],
    }),
    "settings-mentions": () => {
      if (older) throw new ApiError("not_found", "Not found", 404);
      return { level: "edit" };
    },
    "mention-questions": () => {
      if (older) throw new ApiError("not_found", "Not found", 404);
      return { items: decided ? [] : [item] };
    },
    "mention-decide": () => {
      decided = true;
    },
    "share-person-set": () => ({}),
  });
  return { ...on(aView({ replies: [aReply({ text: "Thanks @mai" })] })), client };
}
it.each([true, false])("answers one mention by account: allow %s", async (allow) => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(screen.getByText(/later mentions of this person, then with Can edit/)).toBeTruthy();
  await fireEvent.press(screen.getByText(allow ? "Allow" : "Don't allow"));
  expect(s.client.call).toHaveBeenCalledWith("mention-decide", {
    params: { id: "t1", person: "p3" },
    body: allow ? { allow, remember: true } : { allow },
  });
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
it("says when the questions could not be read, and reads them again", async () => {
  const s = mentioned();
  const call = s.client.call.getMockImplementation()!;
  let offline = true;
  s.client.call.mockImplementation(async (name, opts) => {
    if (offline && name === "mention-questions") throw new ApiError("offline", "Offline", 0);
    return call(name, opts);
  });
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText("Couldn't load mentions.")).toBeTruthy();
  offline = false;
  await fireEvent.press(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(screen.queryByText("Couldn't load mentions.")).toBeNull();
  offline = true;
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(screen.getByText(/Ask @lan to check/)).toBeTruthy();
});
it("dismisses a mention allowed on another artifact", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await screen.findByText(/Ask @lan to check/);
  await s.client.call("mention-decide", { params: { id: "t2", person: "p3" }, body: { allow: true } });
  await act(async () =>
    s.sync.onChange.mock.calls.forEach(([hear]) =>
      hear({ seq: 1, kind: "sharing.changed", thread: "t2", ref: "mention-shared:p3", at: 1 }),
    ),
  );
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
it("opens the person of a mention and confirms removal", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "mention", handle: "mai", k: "test-key" }) },
  });
  expect(await screen.findByText("Mai Tran")).toBeTruthy();
  expect(screen.getByText("Can view")).toBeTruthy();
  await fireEvent.press(screen.getByTestId("person-remove"));
  await fireEvent.press(screen.getByTestId("person-yes"));
  expect(s.client.call).toHaveBeenCalledWith("share-person-set", { params: { id: "t1", person: "p2" }, body: { removed: true } });
});

it("lights a mention in a sent reply but never offers a member removal or decisions", async () => {
  const s = mentioned("edit");
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  await fireEvent.press(await screen.findByText("@mai"));
  expect(await screen.findByText("Mai Tran")).toBeTruthy();
  expect(screen.queryByTestId("person-remove")).toBeNull();
  expect(s.client.call.mock.calls.some(([name]) => name === "mention-questions")).toBe(false);
});
it("does not light a mention with just sharing on an old server", async () => {
  const s = mentioned("owner", true);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "mention", handle: "mai", k: "test-key" }) },
  });
  expect(screen.queryByText("Mai Tran")).toBeNull();
});

it("uses the existing sharing read for mentions", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
});

it("checks for mention requests even if the server does not advertise sharing", async () => {
  const s = mentioned("owner", false, ["member-agents", "give"]);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
  expect(screen.getByTestId("artifact-who")).toHaveTextContent("Shared with 1");
});
it("lights a mention at the start of an answer inside its quotation marks", async () => {
  const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
  const reply = aReply({ kind: "answer", question: "q1", text: "@mai knows", delivered: true });
  const s = { ...on(aView({ questions: [q], replies: [reply] })), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await within(screen.getByTestId("answered-row")).findByText("@mai")).toBeTruthy();
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  expect(within(screen.getByTestId("sent-reply")).getByText("@mai")).toBeTruthy();
});

it("retries the fallback probe when sync reconnects", async () => {
  const s = mentioned("owner", false, ["member-agents", "give"]);
  const call = s.client.call.getMockImplementation()!;
  let offline = true;
  s.client.call.mockImplementation(async (name, opts) => {
    if (offline && name === "settings-mentions") throw new ApiError("offline", "Offline", 0);
    return call(name, opts);
  });
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(s.client.call).toHaveBeenCalledWith("settings-mentions");
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
  offline = false;
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(screen.queryByText(/Ask @lan to check/)).toBeTruthy();
  expect(s.client.call.mock.calls.filter(([name]) => name === "sharing")).toHaveLength(1);
});

it("a pending question read cannot undo a successful decision", async () => {
  const s = mentioned();
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  let release!: () => void;
  const barrier = new Promise<void>((resolve) => {
    release = resolve;
  });
  const call = s.client.call.getMockImplementation()!;
  let waiting = false;
  s.client.call.mockImplementation(async (name, opts) => {
    const result = await call(name, opts);
    if (name === "mention-questions" && !waiting) {
      waiting = true;
      await barrier;
    }
    return result;
  });
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(waiting).toBe(true);
  await fireEvent.press(screen.getByText("Don't allow"));
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
  await act(async () => release());
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});

it.each([
  "Chị xem:\n\n~~~\n@mai\n~~~",
  "~~~~\n~~~\n@mai\n~~~~",
  "Intro\n\n    @mai",
  "[@mai][m]\n\n[m]: https://example.org",
  "[@mai]\n\n[@mai]: /home",
])("leaves code or a link plain: %s", async (text) => {
  const s = { ...on(aView({ replies: [aReply({ text })] })), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(await screen.findByText(/Ask @lan to check/)).toBeTruthy();
  await fireEvent(screen.getByTestId("webview"), "message", {
    nativeEvent: { data: JSON.stringify({ type: "marker", id: "r1", k: "test-key" }) },
  });
  expect(within(screen.getByTestId("sent-reply")).queryByText("@mai")).toBeNull();
});

it("does not probe an unsupported mention endpoint again on resync", async () => {
  const s = mentioned("owner", true, ["give"]);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await act(async () => s.sync.onChange.mock.calls.forEach(([hear]) => hear()));
  expect(s.client.call.mock.calls.filter(([name]) => name === "settings-mentions")).toHaveLength(1);
  expect(s.client.call.mock.calls.some(([name]) => name === "sharing")).toBe(false);
});

it("keeps code in the answer plain and lights prose in its separate note", async () => {
  const q = aQuestion({ id: "q1", post_id: "p1", status: "answered", waiting: false });
  const reply = aReply({ kind: "answer", question: "q1", text: "~~~\n@mai", note: "Ask @mai", delivered: true });
  const s = { ...on(aView({ questions: [q], replies: [reply] })), client: mentioned().client };
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  expect(within(screen.getByTestId("answered-row")).getAllByText("@mai")).toHaveLength(1);
});

it("explains an owner mention and offers Invite on the artifact", async () => {
  const s = mentioned("owner", false, ["share"], true);
  await show(<ArtifactScreen id="t1" bar={bar} />, s);
  await screen.findByText(/Ask @lan to check/);
  expect(screen.queryByText("Your mention didn’t invite @lan")).toBeTruthy();
  expect(screen.getByText(/You wrote: /)).toBeTruthy();
  await fireEvent.press(screen.getByText("Invite"));
  expect(s.client.call).toHaveBeenCalledWith("mention-decide", { params: { id: "t1", person: "p3" }, body: { allow: true } });
  expect(screen.queryByText(/Ask @lan to check/)).toBeNull();
});
