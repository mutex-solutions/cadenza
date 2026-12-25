import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import type { ThreadView } from "@cadenza/app-transport/api";
import { aThread, aView, fakeClient, fakeShell, fakeSync, renderInApp } from "../../test/artifact";
import { screenReaderProblems } from "../../test/a11y";
import { ArtifactScreen } from "./ArtifactScreen";

jest.mock("react-native-webview", () => {
  const React = jest.requireActual<typeof import("react")>("react");
  const { View } = jest.requireActual<typeof import("react-native")>("react-native");
  return { WebView: (props: object) => React.createElement(View, { ...props, testID: "webview" }) };
});
jest.mock("../../native/bridgeKey", () => ({ newBridgeKey: () => "test-key" }));

async function open(extra: Partial<ThreadView>) {
  const client = fakeClient({
    "access-requests": () => ({ requests: [] }),
    sessions: () => ({ sessions: [] }),
    "thread-status": () => ({}),
    "archived-seen": () => ({}),
  });
  const sync = fakeSync({ t1: aView({ thread: aThread({ status: "archived" }), ...extra }) });
  const shell = fakeShell();
  await renderInApp(<ArtifactScreen id="t1" bar={{ onBack: jest.fn() }} />, { client, sync, shell });
  return { client, sync, shell };
}

describe("an archived artifact on the phone", () => {
  beforeEach(() => void jest.useFakeTimers());
  afterEach(() => void jest.useRealTimers());

  it("says which agent archived it and when, and comes back in one tap", async () => {
    const { client, sync, shell } = await open({ archived_by: { agent: "claude-code", at: Date.now() - 2 * 3_600_000 } });
    expect(screen.getByText("Archived by Claude Code · 2h")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    // Only its row in Archived counts as seen.
    await act(() => jest.advanceTimersByTimeAsync(1000));
    expect(client.call.mock.calls.some(([name]) => name === "archived-seen")).toBe(false);
    await fireEvent.press(screen.getByRole("button", { name: "Restore Login redesign" }));
    expect(client.call).toHaveBeenCalledWith("thread-status", { params: { id: "t1" }, body: { status: "active" } });
    expect(sync.refreshThread).toHaveBeenCalledWith("t1");
    expect(shell.toast.mock.calls[0]![0]).toBe("Restored");
  });

  it("names nobody when you archived it", async () => {
    await open({});
    expect(screen.getByText("Archived")).toBeTruthy();
    expect(screen.queryByText(/^Archived by/)).toBeNull();
  });
});
