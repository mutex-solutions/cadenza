import { describe, expect, it } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { ApiError } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { LOCAL, PUBLIC, showPage } from "../../test/settingsPage";
import { tap, withClock } from "../../test/tap";
import { SharingPage } from "./SharingPage";

const COPY: SentCopy = {
  id: "sc1",
  artifact_id: "t_1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  host: "Mutex",
  link: "https://mutex.test/p/x",
  version: 1,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 0,
  updated_at: 0,
};
const HOST: ShareHost = {
  id: "h1",
  name: "Mutex",
  url: "https://mutex.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
const PENDING = { id: "cs_1", code: "KQ7-4XM", confirm_url: "https://cz.work.test/connect?code=KQ7-4XM", expires: 0, status: "pending" };

const show = (hosts: ShareHost[], answers: Record<string, unknown> = {}, serverUrl?: string) =>
  showPage(<SharingPage pollMs={5} />, { version: { ...LOCAL, share_hosts: true }, "share-hosts": { hosts }, ...answers }, { serverUrl });
const press = (id: string) => fireEvent.press(screen.getByTestId(id));

describe("Sharing", () => {
  it("says how many copies each publishing server holds, and lets agents publish to the only one", async () => {
    const { call } = await show([{ ...HOST, copies: [COPY] }], { "share-host-set": HOST });
    expect(await screen.findByRole("button", { name: "Mutex, 1 copy" })).toBeTruthy();
    await press("agents-publish");
    expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { agents_may_publish: true } });
    expect(screenReaderProblems()).toEqual([]);
  });

  it("keeps new public pages up to date, or not", async () => {
    await show([]);
    expect(screen.getByText("This phone only")).toBeTruthy();
    const on = () => screen.getByTestId("sync-new-copies").props.accessibilityState.checked as boolean;
    const before = on();
    await fireEvent.press(screen.getByRole("switch", { name: "Auto-update new pages. This phone only" }));
    expect(on()).toBe(!before);
  });

  it("asks for each server by itself when there are several", async () => {
    const { call } = await show([HOST, { ...HOST, id: "h2", name: "Acme" }], { "share-host-set": HOST });
    await fireEvent.press(await screen.findByTestId("host-h2"));
    expect(screen.queryByTestId("agents-publish")).toBeNull();
    await press("host-agents-publish");
    expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h2" }, body: { agents_may_publish: true } });
  });

  it("removes one after asking", async () => {
    const { call, shell } = await show([HOST], { "share-host-remove": undefined });
    await fireEvent.press(await screen.findByTestId("host-h1"));
    await press("host-remove");
    expect(screen.getByText("Remove Mutex?")).toBeTruthy();
    await press("ask-no");
    expect(call).not.toHaveBeenCalledWith("share-host-remove", expect.anything());
    await press("host-h1");
    await press("host-remove");
    await press("ask-yes");
    expect(call).toHaveBeenCalledWith("share-host-remove", { params: { id: "h1" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Removed Mutex. Its copies stay there"));
    expect(screen.queryByTestId("ask-sheet")).toBeNull();
  });

  it("says that a server ended the connection, and connects it again by a code", async () => {
    const { call } = await show([{ ...HOST, disconnected: true }], { "connection-start": PENDING, "connection-status": PENDING });
    await fireEvent.press(await screen.findByRole("button", { name: "Connect, Mutex, Disconnected" }));
    expect(call).toHaveBeenCalledWith("connection-start", { body: { url: "https://mutex.test" } });
    expect(await screen.findByRole("header", { name: "Confirm on the server" })).toBeTruthy();
    expect(screen.queryByTestId("sheet-close")).toBeNull();
    expect(screen.getByRole("button", { name: "Open the server" })).toBeTruthy();
    expect(screen.getByText(/^Open the server, signed in.*confirm code KQ7-4XM/)).toBeTruthy();
    expect(screen.queryByText(/source/i)).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says that the list can't be read, not that there is none", async () => {
    await show([], { "share-hosts": new ApiError("offline", "Can't reach the server", 0) });
    expect(await screen.findByText("Can't reach the server.")).toBeTruthy();
  });

  it("says on the page why it can't connect again", async () => {
    await show([{ ...HOST, disconnected: true }], { "connection-start": new ApiError("invalid", "no Cadenza server answered", 400) });
    await fireEvent.press(await screen.findByTestId("host-fault-h1-fix"));
    expect(await screen.findByText("No Cadenza server answered.")).toBeTruthy();
  });

  it("says a server disconnected this one, asks nothing of it, and still removes it", async () => {
    await show([{ ...HOST, disconnected: true }]);
    await fireEvent.press(await screen.findByRole("button", { name: "Mutex, 0 copies" }));
    expect(screen.queryByTestId("agents-publish")).toBeNull();
    expect(screen.queryByTestId("host-agents-publish")).toBeNull();
    expect(screen.getByTestId("host-remove")).toBeTruthy();
  });

  it("renames one when its field is left, and only when the name changed", async () => {
    const { call, shell } = await show([HOST], { "share-host-set": { ...HOST, name: "Work share" } });
    await fireEvent.press(await screen.findByTestId("host-h1"));
    const field = screen.getByTestId("host-name");
    expect(field.props.value).toBe("Mutex");
    await fireEvent(field, "endEditing");
    expect(call).not.toHaveBeenCalledWith("share-host-set", expect.anything());
    await fireEvent.changeText(field, " Work share ");
    await fireEvent(field, "endEditing");
    expect(call).toHaveBeenCalledWith("share-host-set", { params: { id: "h1" }, body: { name: "Work share" } });
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Renamed"));
  });

  it("takes a copy down after asking, also after a double tap on Unpublish", () =>
    withClock(async (later) => {
      const { call } = await show([{ ...HOST, copies: [COPY] }], { "copy-remove": undefined });
      const row = await screen.findByTestId("host-h1");
      later(1000);
      await tap(row);
      expect(screen.getByText("https://mutex.test/p/x")).toBeTruthy();
      later(1000);
      await tap(screen.getByRole("button", { name: "Unpublish: Plan" }));
      expect(screen.getByText(/The link stops working\./)).toBeTruthy();
      later(200);
      await tap(screen.getByTestId("host-copy-remove"));
      expect(call).not.toHaveBeenCalledWith("copy-remove", expect.anything());
      later(500);
      await tap(screen.getByTestId("host-copy-remove"));
      await waitFor(() => expect(call).toHaveBeenCalledWith("copy-remove", { params: { id: "sc1" } }));
    }));

  it("says that a copy was not confirmed", async () => {
    await show([{ ...HOST, copies: [{ ...COPY, link: undefined, state: "unconfirmed" }] }]);
    await fireEvent.press(await screen.findByTestId("host-h1"));
    expect(screen.getByText("Published on Mutex · not confirmed")).toBeTruthy();
  });

  it("connects a server by the code it confirms", async () => {
    let confirmed = false;
    const { call, shell } = await show([], {
      "connection-start": PENDING,
      // The code is on the screen only until the other server says yes.
      "connection-status": () => ({ ...PENDING, ...(confirmed && { status: "connected", host_id: "h2" }) }),
    });
    await press("add-share-host");
    await fireEvent.changeText(screen.getByTestId("host-url"), "https://cz.work.test");
    await press("host-add");
    await waitFor(() => expect(call).toHaveBeenCalledWith("connection-start", { body: { url: "https://cz.work.test" } }));
    expect(await screen.findByText(/confirm code KQ7-4XM/)).toBeTruthy();
    confirmed = true;
    await waitFor(() => expect(shell.toast).toHaveBeenCalledWith("Connected. Share now offers it"));
  });

  it("offers only to start again when a connection can't finish", async () => {
    const { call } = await show([], {
      "connection-start": PENDING,
      "connection-status": new ApiError("conflict", "connecting to share.mutex.test did not finish", 409, "start connecting again"),
    });
    await press("add-share-host");
    await press("connect-hosted");
    const again = await screen.findByTestId("connect-again");
    expect(screen.getByText(/did not finish/)).toBeTruthy();
    expect(screen.queryByText(/KQ7-4XM/)).toBeNull();
    await fireEvent.press(again);
    await waitFor(() => expect(screen.queryByTestId("connect-again")).toBeNull());
    expect(call.mock.calls.filter(([name]) => name === "connection-status")).toHaveLength(1);
  });

  it.each([
    ["turned it off", { ...LOCAL, share_hosts: true, hosted_off: true }, undefined],
    ["is Cadenza Hosted itself", PUBLIC, "https://cadenza.mutex.solutions"],
  ])("never offers Cadenza Hosted when the server %s", async (_why, version, url) => {
    await show([], { version }, url);
    await press("add-share-host");
    expect(screen.getByTestId("host-url")).toBeTruthy();
    expect(screen.queryByTestId("connect-hosted")).toBeNull();
  });

  it("has no people on a Local server, and only them on one that publishes nowhere", async () => {
    const people = { handle: "me", name: "Me", who_can_send: "approve", contacts: [], blocked: [], sent_to: [] };
    const { view, call } = await show([], { people });
    await waitFor(() => expect(call).toHaveBeenCalledWith("share-hosts"));
    expect(screen.queryByText("People")).toBeNull();
    await view.unmount();
    await show([], { version: { ...PUBLIC, share_hosts: false }, people });
    expect(await screen.findByRole("header", { name: "People" })).toBeTruthy();
    expect(screen.queryByText("Public links")).toBeNull();
  });
});
