import { describe, expect, it, jest } from "@jest/globals";
import { useState } from "react";
import { AccessibilityInfo, StyleSheet } from "react-native";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { ShareSource } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import type { SendsLeft, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { colorsFor } from "../../lib/palette";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import type { Shell } from "../../app/shell";
import { SheetScroll } from "../../ui/sheetScroll";
import { SendToPerson } from "./SendToPerson";

const ID = expect.any(String);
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

function setup(hosts: ShareHost[], copies: SentCopy[] = [], fail = false, here: ShareSource = HERE, left?: SendsLeft) {
  const client = fakeClient({
    // A server from before v0.3.8: it says nothing of @names.
    people: () => ({ handle: "" }),
    "share-host-handle": () => ({ server: "cz.work.test" }),
    "copy-send": (o) => {
      if (fail && (o as { body: { to: string } }).body.to !== "@mai") throw new PlainError("No one with that handle");
      return {};
    },
  });
  const onDone = jest.fn();
  const shell = fakeShell();
  return { client, shell, onDone, ui: <SendToPerson id="t1" here={here} data={{ hosts, copies, left }} onDone={onDone} /> };
}

describe("SendToPerson", () => {
  it("lets the address field grow with large text, with an example that can be read", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    const field = StyleSheet.flatten(screen.getByTestId("share-to").props.style);
    expect([field.height, field.minHeight]).toEqual([undefined, 44]);
    expect(screen.getByTestId("share-to").props.placeholderTextColor).toBe(colorsFor("light", null).colors.muted);
  });
  it("shows a local error for an invalid recipient without sending", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "mai@");
    await fireEvent.press(screen.getByTestId("share-send"));
    expect(s.client.call).not.toHaveBeenCalledWith("copy-send", expect.anything());
    expect(screen.getByText("Not an @name or email.")).toBeTruthy();
  });

  it("forgets the server's refusal once the address changes", async () => {
    const s = setup([], [], true);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@nobody");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(screen.getByTestId("share-error")).toBeTruthy());
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    expect(screen.queryByTestId("share-error")).toBeNull();
    expect(screen.getByText("No one with that handle.")).toBeTruthy();
  });

  it("sends to several with one press, says how many, and keeps only who was refused", async () => {
    const s = setup([], [], true);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai, @bao,");
    await fireEvent.changeText(screen.getByTestId("share-to"), "chi@example.com");
    expect(screen.getByRole("button", { name: "Send to 3" })).toBeTruthy();
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(screen.getByTestId("share-error")).toHaveTextContent("Not sent to 2 people."));
    expect(s.shell.toast).toHaveBeenCalledWith("Sent to @mai");
    expect(s.onDone).toHaveBeenCalledTimes(1);
    expect(screen.getAllByTestId("person")).toHaveLength(2);
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    const sends = () => s.client.call.mock.calls.filter(([route]) => route === "copy-send");
    await waitFor(() => expect(sends()).toHaveLength(5));
    const calls = sends().map(([, o]) => (o as { body: { to: string; send_id: string } }).body);
    expect(calls.map((b) => b.to)).toEqual(["@mai", "@bao", "chi@example.com", "@bao", "chi@example.com"]);
    expect(calls[3]!.send_id).toBe(calls[1]!.send_id);
  });

  it("says who got it and who didn't, also when the next person is typed while it sends", async () => {
    const s = setup([], [], true);
    const answer = s.client.call.getMockImplementation()!;
    let open = () => {};
    const gate = new Promise<void>((r) => (open = r));
    s.client.call.mockImplementation(async (...call) => {
      await gate;
      return answer(...call);
    });
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai, @bao,");
    await fireEvent.press(screen.getByTestId("share-send"));
    await fireEvent.changeText(screen.getByTestId("share-to"), "chi");
    open();
    await waitFor(() => expect(screen.getByTestId("share-error")).toHaveTextContent("Not sent to @bao."));
    await fireEvent.changeText(screen.getByTestId("share-to"), "chin");
    expect(screen.queryByTestId("share-error")).toBeNull();
  });

  it("says before sending when the list is over what is left", async () => {
    const s = setup([], [], false, HERE, { copies: 1, invites: 20 });
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai, @bao");
    expect(screen.getByText("You can send 1 more this hour. The rest stay here.")).toBeTruthy();
  });

  it("goes on when Share is closed, and then says who didn't get it", async () => {
    const s = setup([], [], true);
    const answer = s.client.call.getMockImplementation()!;
    let open = () => {};
    const gate = new Promise<void>((r) => (open = r));
    s.client.call.mockImplementation(async (...call) => {
      await gate;
      return answer(...call);
    });
    const { unmount } = await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai, @bao, @chi,");
    await fireEvent.press(screen.getByTestId("share-send"));
    await unmount();
    open();
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Not sent to @bao, @chi. Open Share to try again."));
  });

  it("says that a copy may have arrived when its answer was lost, also once Share is closed", async () => {
    const spoken = jest.spyOn(AccessibilityInfo, "announceForAccessibility").mockImplementation(() => undefined);
    const s = setup([]);
    const answer = s.client.call.getMockImplementation()!;
    let gate = Promise.resolve();
    s.client.call.mockImplementation(async (...call) => {
      if (call[0] === "copy-send") await gate.then(() => Promise.reject(new ApiError("offline", "no answer", 0)));
      return call[0] === "version" ? { features: ["send-once"] } : answer(...call);
    });
    const { unmount } = await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(spoken).toHaveBeenCalledWith("It may have reached @mai. Press Send again: no one gets it twice."));
    // Seen once, in the box of the person.
    expect(screen.getByText(/^The server didn't respond, so it may have arrived\./)).toBeTruthy();
    expect(screen.queryByTestId("share-error")).toBeNull();
    let lose = () => {};
    gate = new Promise<void>((r) => (lose = r));
    await fireEvent.press(screen.getByTestId("share-send"));
    await unmount();
    lose();
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("It may have reached @mai. Open Share and look at the copies first."));
  });

  it("sends a trimmed address and has no Via with one destination", async () => {
    const s = setup([]);
    await renderInApp(s.ui, s);
    expect(screen.queryByTestId("share-via")).toBeNull();
    expect(screen.getByTestId("share-send").props.accessibilityState.disabled).toBe(true);
    await fireEvent.changeText(screen.getByTestId("share-to"), " @mai ");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai", send_id: ID } }),
    );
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
      expect(s.client.call).toHaveBeenCalledWith("copy-send", {
        params: { id: "t1" },
        body: { to: "mai@example.com", host_id: "h2", send_id: ID },
      }),
    );
  });

  it("asks to look at each @name again once another server is chosen", async () => {
    const s = setup([WORK, { ...WORK, id: "h3", name: "Club", url: "https://cz.club.test" }]);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai, chi@example.com,");
    await fireEvent.press(screen.getByRole("tab", { name: "Club" }));
    await waitFor(() => expect(screen.getByText("On Club this could be someone else. Press to check.")).toBeTruthy());
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(s.client.call).toHaveBeenCalledWith("copy-send", expect.anything()));
    const to = s.client.call.mock.calls.filter(([route]) => route === "copy-send").map(([, o]) => (o as { body: { to: string } }).body.to);
    expect(to).toEqual(["chi@example.com"]);
  });

  it("can't change Via while it sends: the name on the line is that source's", async () => {
    const s = setup([WORK]);
    const answer = s.client.call.getMockImplementation()!;
    let open = () => {};
    const gate = new Promise<void>((r) => (open = r));
    s.client.call.mockImplementation(async (...call) => {
      if (call[0] === "copy-send") await gate;
      return answer(...call);
    });
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() => expect(screen.getByRole("tab", { name: "Work" })).toBeDisabled());
    open();
    await waitFor(() => expect(screen.getByRole("tab", { name: "Work" })).toBeEnabled());
  });

  it("starts Via on the connected source when this one is Local", async () => {
    const s = setup([WORK], [], false, { ...HERE, mode: "local" });
    await renderInApp(s.ui, s);
    expect(screen.queryByRole("tab", { name: "Home" })).toBeNull();
    expect(screen.getByRole("tab", { name: "Work" }).props.accessibilityState.selected).toBe(true);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("share-send"));
    await waitFor(() =>
      expect(s.client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai", host_id: "h2", send_id: ID } }),
    );
  });

  it("says why when it can't send", async () => {
    const s = setup([], [], true);
    await renderInApp(s.ui, s);
    await fireEvent.changeText(screen.getByTestId("share-to"), "@nobody");
    await fireEvent.press(screen.getByTestId("share-send"));
    expect(await screen.findByTestId("share-error")).toHaveTextContent("Not sent to @nobody.");
    expect(screen.getByText("No one with that handle.")).toBeTruthy();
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

  describe("with @names", () => {
    const KEPT = { handle: "", people_field: "known", suggested: "long.dinh", suggested_from: "email" };
    const MAI = { id: "o1", handle: "mai.tran", name: "Mai Tran", known: true };
    const press = (name: string) => fireEvent.press(screen.getByRole("button", { name }));

    it("shows the line on the first send, takes the name with it, and never again", async () => {
      const s = setup([]);
      const client = fakeClient({ people: () => KEPT, "copy-send": () => ({}) });
      await renderInApp(s.ui, { ...s, client });
      expect(await screen.findByText("They will see you as @long.dinh")).toBeTruthy();
      expect(screen.getByLabelText("Email or @name")).toBeTruthy();
      // Above the field: the tests draw at 200 %, where a placeholder is cut.
      expect(screen.getByText("@name or email", { includeHiddenElements: true })).toBeTruthy();
      await fireEvent.changeText(screen.getByTestId("share-to"), "@thu.le");
      await press("Send");
      await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Sent to @thu.le"));
      expect(client.call).toHaveBeenCalledWith("copy-send", {
        params: { id: "t1" },
        body: { to: "@thu.le", send_id: ID, as: "long.dinh" },
      });
      expect(screen.queryByTestId("seen-as")).toBeNull();
    });

    it("sends nothing when the name is not free, and keeps whom it was for", async () => {
      const s = setup([]);
      const client = fakeClient({
        people: () => KEPT,
        "copy-send": () => {
          throw new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_not_free", free: ["long.47"] });
        },
      });
      await renderInApp(s.ui, { ...s, client });
      await screen.findByTestId("seen-as");
      await fireEvent.changeText(screen.getByTestId("share-to"), "@thu.le");
      await press("Send");
      expect(await screen.findByText("@long.dinh isn't available.")).toBeTruthy();
      expect(screen.getByRole("button", { name: "@long.47" })).toBeTruthy();
      // Said once, at the name.
      expect(screen.queryByTestId("share-error")).toBeNull();
      expect(s.shell.toast).not.toHaveBeenCalled();
      // Without an error on the person: it is about the name.
      expect(screen.getByLabelText("@thu.le")).toBeTruthy();
    });

    it("asks the sheet to bring the field and whom it offers into sight, not before the field is used", async () => {
      const s = setup([]);
      const client = fakeClient({ people: () => KEPT, "people-find": () => ({ people: [MAI] }) });
      const show = jest.fn();
      await renderInApp(<SheetScroll.Provider value={show}>{s.ui}</SheetScroll.Provider>, { ...s, client });
      const grows = () =>
        fireEvent(screen.getByTestId("share-who"), "layout", { nativeEvent: { layout: { x: 0, y: 0, width: 300, height: 200 } } });
      await grows();
      expect(show).not.toHaveBeenCalled();
      await fireEvent(screen.getByTestId("share-to"), "focus");
      expect(show).toHaveBeenCalledTimes(1);
      await grows();
      expect(show).toHaveBeenCalledTimes(2);
    });

    it("offers people once the field is used, and a press puts one in it", async () => {
      const s = setup([]);
      const client = fakeClient({ people: () => KEPT, "people-find": () => ({ people: [MAI] }) });
      await renderInApp(s.ui, { ...s, client });
      expect(client.call).not.toHaveBeenCalledWith("people-find", expect.anything());
      await fireEvent(screen.getByTestId("share-to"), "focus");
      await fireEvent.press(await screen.findByRole("button", { name: "Mai Tran, @mai.tran" }));
      expect(screen.getByLabelText("@mai.tran")).toBeTruthy();
      expect(screen.queryByRole("button", { name: "Mai Tran, @mai.tran" })).toBeNull();
    });

    it("puts a send on the source it went through, also when that one is gone before the answer", async () => {
      const CLUB: ShareHost = { ...WORK, id: "h3", name: "Club", url: "https://club.test" };
      let answer = () => {};
      const gate = new Promise<void>((r) => (answer = r));
      const client = fakeClient({
        "share-host-handle": (o) => {
          const work = (o as { params: { id: string } }).params.id === "h2";
          return work ? { suggested: "private", server: "cz.work.test" } : { suggested: "club.mai", server: "club.test" };
        },
        "copy-send": () => gate.then(() => ({})),
      });
      let leave = () => {};
      function Share() {
        const [hosts, setHosts] = useState([WORK, CLUB]);
        leave = () => setHosts([CLUB]);
        return <SendToPerson id="t1" here={{ ...HERE, mode: "local" }} data={{ hosts, copies: [] }} onDone={jest.fn()} />;
      }
      const sends = () => client.call.mock.calls.filter(([r]) => r === "copy-send").map(([, o]) => (o as { body: object }).body);
      await renderInApp(<Share />, { client, shell: fakeShell() });
      await screen.findByText("They will see you as @private on cz.work.test");
      await fireEvent.changeText(screen.getByTestId("share-to"), "@mai");
      await press("Send");
      await waitFor(() => expect(sends()).toHaveLength(1));
      await act(async () => leave());
      expect(screen.getByText("The server you chose is not connected any more. Choose another one.")).toBeTruthy();
      await act(async () => answer());
      await fireEvent.press(screen.getByRole("tab", { name: "Club" }));
      expect(await screen.findByText("They will see you as @club.mai on club.test")).toBeTruthy();
      await fireEvent.changeText(screen.getByTestId("share-to"), "@bao");
      await press("Send");
      await waitFor(() => expect(sends()).toHaveLength(2));
      expect(sends()).toMatchObject([
        { to: "@mai", host_id: "h2", as: "private" },
        { to: "@bao", host_id: "h3", as: "club.mai" },
      ]);
    });

    it("asks the source the copy goes through: its line, and its people when the phone is signed in there", async () => {
      const work = fakeClient({ "people-find": () => ({ people: [MAI] }) });
      const client = fakeClient({
        people: () => KEPT,
        "share-host-handle": () => ({ suggested: "long", suggested_from: "email", server: "cz.work.test" }),
        "people-find": () => ({ people: [] }),
        "copy-send": () => ({}),
      });
      const s = setup([WORK]);
      const conns = { "cz.work.test": { source: { id: "cz.work.test", url: "https://cz.work.test" }, signedIn: true, client: work } };
      const shell = fakeShell({ sources: { ...s.shell.sources, conns } as unknown as Shell["sources"] });
      await renderInApp(s.ui, { client, shell });
      await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
      expect(await screen.findByText("They will see you as @long on cz.work.test")).toBeTruthy();
      await fireEvent(screen.getByTestId("share-to"), "focus");
      await fireEvent.press(await screen.findByRole("button", { name: "Mai Tran, @mai.tran on Work" }));
      await press("Send");
      await waitFor(() =>
        expect(client.call).toHaveBeenCalledWith("copy-send", {
          params: { id: "t1" },
          body: { to: "@mai.tran", host_id: "h2", send_id: ID, as: "long" },
        }),
      );
    });

    it("asks a source whose server moved for its people, at the address it has now", async () => {
      const work = fakeClient({ "people-find": () => ({ people: [MAI] }) });
      const client = fakeClient({
        people: () => KEPT,
        "share-host-handle": () => ({ suggested: "long", suggested_from: "email", server: "cz.work.test" }),
        "people-find": () => ({ people: [] }),
      });
      const s = setup([WORK]);
      // Added at another address than the one it is at, which is the one the copy goes through.
      const conns = { "old.work.test": { source: { id: "old.work.test", url: WORK.url }, signedIn: true, client: work } };
      const shell = fakeShell({ sources: { ...s.shell.sources, conns } as unknown as Shell["sources"] });
      await renderInApp(s.ui, { client, shell });
      await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
      await fireEvent(screen.getByTestId("share-to"), "focus");
      expect(await screen.findByRole("button", { name: "Mai Tran, @mai.tran on Work" })).toBeTruthy();
    });

    it("keeps the old words, without a line, on a server from before", async () => {
      const s = setup([]);
      const client = fakeClient({ people: () => ({ handle: "" }), "copy-send": () => ({}) });
      await renderInApp(s.ui, { ...s, client });
      await fireEvent.changeText(screen.getByLabelText("Email or @name"), "@mai");
      await press("Send");
      await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Sent to @mai"));
      expect(client.call).toHaveBeenCalledWith("copy-send", { params: { id: "t1" }, body: { to: "@mai", send_id: ID } });
      expect(screen.queryByTestId("seen-as")).toBeNull();
    });
  });
});

it.each(["Work", "Club"])("asks which server a copy goes through when %s, begun on or chosen, is gone", async (at) => {
  const CLUB: ShareHost = { ...WORK, id: "h3", name: "Club", url: "https://club.test" };
  const client = fakeClient({ "share-host-handle": () => ({}), "copy-send": () => ({}) });
  let leave = () => {};
  function Share() {
    const [hosts, setHosts] = useState([WORK, CLUB]);
    leave = () => setHosts([WORK, CLUB].filter((h) => h.name !== at));
    return <SendToPerson id="t1" here={{ ...HERE, mode: "local" }} data={{ hosts, copies: [] }} onDone={jest.fn()} />;
  }
  await renderInApp(<Share />, { client, shell: fakeShell() });
  if (at === "Club") await fireEvent.press(screen.getByRole("tab", { name: at }));
  await fireEvent.changeText(screen.getByTestId("share-to"), "mai@example.com");
  await act(async () => leave());
  expect(screen.getByText("The server you chose is not connected any more. Choose another one.")).toBeTruthy();
  expect(screen.getByTestId("share-send")).toBeDisabled();
  await fireEvent(screen.getByTestId("share-to"), "submitEditing");
  await fireEvent(screen.getByTestId("share-to"), "submitEditing");
  expect(client.call).not.toHaveBeenCalledWith("copy-send", expect.anything());
  await fireEvent.press(screen.getByRole("tab", { name: at === "Club" ? "Work" : "Club" }));
  expect(screen.queryByText(/not connected any more/)).toBeNull();
});
