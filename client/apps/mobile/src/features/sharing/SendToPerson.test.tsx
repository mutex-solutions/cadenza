import { describe, expect, it, jest } from "@jest/globals";
import { StyleSheet } from "react-native";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { ShareSource } from "@cadenza/app-state";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { colorsFor } from "../../lib/palette";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { SendToPerson } from "./SendToPerson";

const HERE = { name: "Home", url: "https://cadenza.test" };
const WORK: ShareHost = {
  id: "h2",
  name: "Work",
  url: "https://cz.work.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
const SENT: SentCopy = {
  id: "c2",
  artifact_id: "t1",
  title: "Plan",
  audience: "person",
  to: "@bao",
  version: 2,
  behind: 0,
  sync: "manual",
  state: "opened",
  created_at: 0,
  updated_at: 0,
};

function setup(hosts: ShareHost[], copies: SentCopy[] = [], fail = false, here: ShareSource = HERE) {
  const client = fakeClient({
    "copy-send": () => {
      if (fail) throw new Error("No one with that handle");
      return {};
    },
  });
  const onDone = jest.fn();
  const shell = fakeShell();
  return { client, shell, onDone, ui: <SendToPerson id="t1" here={here} hosts={hosts} copies={copies} onDone={onDone} /> };
}

describe("SendToPerson", () => {
  it("lets the address field grow with large text, with an example that can be read", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    const field = StyleSheet.flatten(screen.getByTestId("share-to").props.style);
    expect([field.height, field.minHeight]).toEqual([undefined, 44]);
    expect(screen.getByTestId("share-to").props.placeholderTextColor).toBe(colorsFor("light", null).colors.mutedOnFill);
  });
  it("shows a local error for an invalid recipient without sending", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "mai@");
    await fireEvent.press(screen.getByTestId("share-send"));
    expect(s.client.call).not.toHaveBeenCalled();
    expect(screen.getByText(/Enter an @handle/)).toBeTruthy();
  });

  it("forgets the server's refusal once the address changes", async () => {
    const s = setup([], [], true);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@nobody");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(screen.getByTestId("share-error")).toBeTruthy());
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    expect(screen.queryByTestId("share-error")).toBeNull();
  });

  it("sends a trimmed address and has no Via with one destination", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    expect(screen.queryByTestId("share-via")).toBeNull();
    expect(screen.getByTestId("share-send").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("share-to"), " @mai ");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai" } }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Sent to @mai"));
    expect(s.onDone).toHaveBeenCalledTimes(1);
  });

  it("offers Via, named, with more than one destination", async () => {
    const s = setup([WORK]);
    await renderInApp(s.ui, s);
    expect(screen.getByRole("tab", { name: "Home" }).props.accessibilityState.selected).toBe(true);
    await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
    await fireEvent.changeText(screen.getByTestId("share-to"), "mai@example.com");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "mai@example.com", host_id: "h2" } }),
    );
  });

  it("starts Via on the connected source when this one is Local", async () => {
    const s = setup([WORK], [], false, { ...HERE, mode: "local" });
    await renderInApp(s.ui, s);
    expect(screen.queryByRole("tab", { name: "Home" })).toBeNull();
    expect(screen.getByRole("tab", { name: "Work" }).props.accessibilityState.selected).toBe(true);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai", host_id: "h2" } }),
    );
  });

  it("says why when it can't send", async () => {
    const s = setup([], [], true);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@nobody");
    await fireEvent.press(screen.getByTestId("share-send"));
    expect((await screen.findByTestId("share-error")).props.children).toMatch(/No one with that handle/);
    expect(s.shell.toast).not.toHaveBeenCalled();
  });

  it("lists the copies people have, each with its state and controls", async () => {
    const s = setup([], [SENT, { ...SENT, id: "c3", audience: "public" }]);
    await renderInApp(s.ui, s);
    expect(screen.getByText("@bao")).toBeTruthy();
    expect(screen.getByText("Opened · version 2")).toBeTruthy();
    expect(
      screen.getAllByRole("switch", { name: "Keep the copy sent to @bao up to date, New versions go to the copy on their own." }),
    ).toHaveLength(1);
    expect(screen.queryByTestId("share-person-c3")).toBeNull();
  });
});
