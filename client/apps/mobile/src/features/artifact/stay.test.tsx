// A new version while questions are open on the one you read: the screen stays, says so, and moves when you ask.
import { expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import type { ThreadView } from "@cadenza/app-transport/api";
import { aQuestion, aView, fakeClient, fakeSync, renderInApp } from "../../test/artifact";
import { ArtifactScreen } from "./ArtifactScreen";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: (props: object) => React.createElement(View, { ...props, testID: "webview" }) };
});
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

const p1 = aView().posts[0]!;
const p2 = { ...p1, id: "p2", seq: 2, title: "Second draft" };
const p3 = { ...p1, id: "p3", seq: 3, title: "Third draft" };
const asks = (posts = [p1], status = "open") => aView({ posts, questions: [aQuestion({ post_id: "p1", status })] });

/** The artifact open on the phone, first from the copy saved there when saved is given. */
async function open(first: ThreadView, saved?: ThreadView) {
  const listeners = new Set<() => void>();
  let state = fakeSync(saved ? { t1: saved } : {}).getState();
  const sync = { ...fakeSync(), getState: () => state, subscribe: (f: () => void) => (listeners.add(f), () => void listeners.delete(f)) };
  const client = fakeClient({ "access-requests": () => ({ requests: [] }), sessions: () => ({ sessions: [] }) });
  await renderInApp(<ArtifactScreen id="t1" bar={{ onBack: jest.fn() }} />, {
    client,
    sync: sync as unknown as ReturnType<typeof fakeSync>,
  });
  const arrives = (next: ThreadView) =>
    act(async () => {
      state = { ...state, threads: { t1: next } };
      for (const f of listeners) f();
    });
  await arrives(first);
  return arrives;
}
const shows = (name: RegExp) => screen.getByRole("tab", { name }).props.accessibilityState.selected as boolean;

it("stays on the version with your open questions, and shows the new one when you ask", async () => {
  const arrives = await open(asks());
  await arrives(asks([p1, p2]));
  expect(shows(/Version 1/)).toBe(true);
  expect(screen.getByText("Version 2 is here · Show")).toBeTruthy();
  await arrives(asks([p1, p2, p3]));
  await fireEvent.press(screen.getByText("Version 3 is here · Show"));
  expect(shows(/Version 3/)).toBe(true);
  expect(screen.queryByTestId("newer-version")).toBeNull();
});

it("doesn't jump away when the last question is answered or taken back", async () => {
  const arrives = await open(asks());
  await arrives(asks([p1, p2]));
  await arrives(asks([p1, p2], "withdrawn"));
  expect(shows(/Version 1/)).toBe(true);
  expect(screen.getByTestId("newer-version")).toBeTruthy();
});

it("moves along from a version whose questions are all answered", async () => {
  const arrives = await open(asks([p1], "answered"));
  await arrives(asks([p1, p2], "answered"));
  expect(shows(/Version 2/)).toBe(true);
});

it("opens on the latest version when only the copy saved on the phone showed the older one", async () => {
  await open(asks([p1, p2]), asks());
  expect(shows(/Version 2/)).toBe(true);
});
