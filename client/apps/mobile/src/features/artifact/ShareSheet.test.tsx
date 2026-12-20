import { describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import type { SentCopy } from "@cadenza/app-transport/api";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { ShareSheet } from "./ShareSheet";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));

const HOST = {
  id: "h1",
  name: "share.example",
  url: "https://share.example",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
const COPY: SentCopy = {
  id: "c1",
  artifact_id: "t1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  host: "share.example",
  link: "https://share.example/p/plan",
  version: 1,
  behind: 2,
  sync: "manual",
  state: "live",
  created_at: 0,
  updated_at: 0,
};

function setup(copies: SentCopy[] = [], fail = false) {
  const client = fakeClient({
    "share-hosts": () => ({ hosts: [HOST] }),
    "artifact-copies": () => ({ copies }),
    "copy-publish": () => ({}),
    "copy-send": () => {
      if (fail) throw new Error("No one with that handle");
      return {};
    },
    "copy-update": () => ({}),
    "copy-sync": () => ({}),
    "copy-remove": () => ({}),
  });
  return { client, shell: fakeShell() };
}

describe("ShareSheet", () => {
  it("offers public links on a Public server that has nowhere to publish yet", async () => {
    const client = fakeClient({
      "share-hosts": () => ({ hosts: [] }),
      "artifact-copies": () => ({ copies: [] }),
      version: () => ({ mode: "public" }),
      "share-host-here": () => HOST,
    });
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, { client, shell: fakeShell() });
    await fireEvent.press(await screen.findByTestId("share-here"));
    await waitFor(() => expect(client.call).toHaveBeenCalledWith("share-host-here"));
  });

  it("offers a person, a public copy on each share host and the link on your server", async () => {
    const s = setup();
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Public link on share.example")).toBeTruthy();
    expect(screen.getByText("Send “Plan” to a person, or make a read-only public link.")).toBeTruthy();
    await fireEvent.press(screen.getByTestId("share-publish-h1"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-publish", { params: { id: "t1" }, body: { host_id: "h1", sync: false } }),
    );
    expect(s.shell.toast).toHaveBeenCalledWith("Published on share.example");
    await fireEvent.press(screen.getByLabelText("Copy the link on your server"));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith(expect.stringContaining("t1"));
  });

  it("sends to a person, and says why when it can't", async () => {
    const s = setup([], true);
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(screen.getByTestId("share-send").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("share-to"), " @mai ");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai" } }));
    expect(await screen.findByTestId("share-error")).toBeTruthy();
  });

  it("shows a public copy with its link, Update copy when behind, Keep in sync and Remove", async () => {
    const s = setup([COPY]);
    await renderInApp(<ShareSheet id="t1" title="Plan" onClose={jest.fn()} />, s);
    expect(await screen.findByText("Public on share.example")).toBeTruthy();
    expect(screen.getByText("share.example/p/plan")).toBeTruthy();
    await fireEvent.press(screen.getByText("Update copy"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-update", { params: { id: "c1" } }));
    await fireEvent.press(screen.getByRole("switch", { name: "Keep the copy on share.example in sync" }));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-sync", { params: { id: "c1" }, body: { sync: true } }));
    await fireEvent.press(screen.getByText("Remove copy from share.example"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-remove", { params: { id: "c1" } }));
  });

  it("renders nothing without an artifact", async () => {
    await renderInApp(<ShareSheet id={null} title="" onClose={jest.fn()} />, setup());
    expect(screen.queryByTestId("share-sheet")).toBeNull();
  });
});
