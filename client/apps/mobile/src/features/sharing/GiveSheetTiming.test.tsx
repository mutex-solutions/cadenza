// Share while answers are late or lost, pages end, places come and go, and the field changes under a press.
import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { StyleSheet } from "react-native";
import { ApiError } from "@cadenza/app-transport";
import type { SentCopy } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { held, HOST, openShare, PAGE, press, SENT, tab } from "../../test/share";
import { tap, withClock } from "../../test/tap";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
const mockStore = new Map<string, string>();
jest.mock("../../native/secureStore", () => ({
  secureStore: {
    getItemAsync: jest.fn(async (k: string) => mockStore.get(k) ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => void mockStore.set(k, v)),
  },
}));
beforeEach(() => {
  mockStore.clear();
  jest.mocked(Clipboard.setStringAsync).mockClear();
});
afterEach(() => void jest.useRealTimers());

const CLUB = { ...HOST, id: "h2", name: "Club", url: "https://club.test" };
const CAN = { set_pages: true, tell: true, match_email: true };
const DOUBT = /this could be someone else\. Press to check\.$/;
const type = (text: string) => fireEvent.changeText(screen.getByTestId("share-to"), text);
/** How something is laid out, without its colours. */
const layout = (testID: string) => {
  const { backgroundColor: _, borderColor: __, ...rest } = StyleSheet.flatten(screen.getByTestId(testID).props.style);
  return rest;
};
const off = (testID: string) => screen.getByTestId(testID).props.accessibilityState.disabled as boolean;
const bodies = (calls: unknown[]) => calls.map((o) => (o as { body: Record<string, unknown> }).body);
const lost = () => {
  throw new ApiError("offline", "No connection", 0);
};

describe("a copy goes where it was meant to go", () => {
  it("keeps the chosen server while you look at the other tab", async () => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    await fireEvent.press(await screen.findByRole("tab", { name: "Club" }));
    await type("@mai");
    await tab("Publish");
    await tab("Send a copy");
    expect(screen.getByRole("tab", { name: "Club" }).props.accessibilityState.selected).toBe(true);
    await press("share-send");
    await waitFor(() => expect(bodies(s.calls("copy-send"))).toEqual([expect.objectContaining({ to: "@mai", host_id: "h2" })]));
  });

  it("asks where to send when the chosen server is not connected any more", async () => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    await fireEvent.press(await screen.findByRole("tab", { name: "Club" }));
    await type("@mai");
    s.state.hosts = [HOST];
    await s.changed();
    expect(screen.getByText("The server you chose is not connected any more. Choose another one.")).toBeTruthy();
    // Nothing is chosen for you.
    expect(screen.getByRole("tab", { name: "Work" }).props.accessibilityState.selected).toBe(false);
    expect(off("share-send")).toBe(true);
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    expect(s.calls("copy-send")).toEqual([]);
    await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
    expect(screen.queryByText(/not connected any more/)).toBeNull();
    // The @handle was for Club.
    expect(screen.getByText(DOUBT)).toBeTruthy();
  });

  it("has each @handle looked at again when it goes through another server, and leaves email addresses", async () => {
    await openShare({ mode: "public" });
    await fireEvent.press(await screen.findByRole("button", { name: "Add @mai" }));
    await type("thu@example.com,");
    await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
    expect(screen.getByRole("button", { name: "@mai, On Work this could be someone else. Press to check." })).toBeTruthy();
    expect(screen.getAllByText(DOUBT)).toHaveLength(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  const GONE = "The server you chose is not connected any more. Choose another one.";
  const sentTo = (s: Awaited<ReturnType<typeof openShare>>) => bodies(s.calls("copy-send")).map((b) => [b.to, b.host_id]);

  it.each([false, true])("waits for a choice even when Via returns (chosen: %s)", async (chosen) => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    if (chosen) await fireEvent.press(await screen.findByRole("tab", { name: "Club" }));
    await type("mai@example.com");
    s.state.hosts = [];
    await s.changed();
    s.state.hosts = [HOST, CLUB];
    await s.changed();
    expect(screen.getByText(GONE)).toBeTruthy();
    expect(off("share-send")).toBe(true);
    const back = screen.getByRole("tab", { name: chosen ? "Club" : "Work" });
    expect(back.props.accessibilityState.selected).toBe(false);
    await fireEvent.press(back);
    await waitFor(() => expect(off("share-send")).toBe(false));
    await press("share-send");
    await waitFor(() => expect(sentTo(s)).toEqual([["mai@example.com", chosen ? "h2" : "h1"]]));
  });

  it("asks when the server it began on goes before anybody is typed", async () => {
    const s = await openShare({ hosts: [CLUB, HOST] });
    s.state.hosts = [HOST];
    await s.changed();
    expect(screen.getByText(GONE)).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Work" }).props.accessibilityState.selected).toBe(false);
    await type("mai@example.com");
    expect(off("share-send")).toBe(true);
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    expect(sentTo(s)).toEqual([]);
    await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
    expect(screen.queryByText(GONE)).toBeNull();
    await waitFor(() => expect(off("share-send")).toBe(false));
    await press("share-send");
    await waitFor(() => expect(sentTo(s)).toEqual([["mai@example.com", "h1"]]));
  });

  it("asks when the server it began on goes while people are typed, also after a look at the other tab", async () => {
    const s = await openShare({ hosts: [CLUB, HOST] });
    await type("@mai,");
    await tab("Publish");
    s.state.hosts = [{ ...CLUB, disconnected: true }, HOST];
    await s.changed();
    await tab("Send a copy");
    expect(screen.getByText(GONE)).toBeTruthy();
    expect(off("share-send")).toBe(true);
    expect(sentTo(s)).toEqual([]);
    await fireEvent.press(screen.getByRole("tab", { name: "Work" }));
    expect(await screen.findByRole("button", { name: "@mai, On Work this could be someone else. Press to check." })).toBeTruthy();
  });

  it("keeps sending when the same connected Via is tapped again", async () => {
    const answer = held<void>();
    const s = await openShare({ hosts: [HOST, CLUB], over: { "copy-send": () => answer.promise.then(() => ({})) } });
    await fireEvent.press(await screen.findByRole("tab", { name: "Club" }));
    await type("@mai, @bao,");
    await press("share-send");
    await waitFor(() => expect(sentTo(s)).toHaveLength(1));
    await fireEvent.press(screen.getByRole("tab", { name: "Club" }));
    await act(async () => answer.resolve());
    expect(sentTo(s)).toEqual([
      ["@mai", "h2"],
      ["@bao", "h2"],
    ]);
  });

  it("stops after the copy already on its way when Via disappears", async () => {
    const answer = held<void>();
    const s = await openShare({ hosts: [CLUB, HOST], over: { "copy-send": () => answer.promise.then(() => ({})) } });
    await type("a@example.com, b@example.com,");
    await waitFor(() => expect(off("share-send")).toBe(false));
    await press("share-send");
    await waitFor(() => expect(sentTo(s)).toHaveLength(1));
    s.state.hosts = [HOST];
    await s.changed();
    expect(screen.getByText(GONE)).toBeTruthy();
    await act(async () => answer.resolve());
    expect(sentTo(s)).toEqual([["a@example.com", "h2"]]);
    expect(screen.getByText("b@example.com")).toBeTruthy();
    expect(screen.queryByText("a@example.com")).toBeNull();
    expect(off("share-send")).toBe(true);
  });

  it("stays on the server it began on when another one comes before it", async () => {
    const s = await openShare({ hosts: [HOST] });
    await type("@mai");
    s.state.hosts = [CLUB, HOST];
    await s.changed();
    await press("share-send");
    await waitFor(() => expect(sentTo(s)).toEqual([["@mai", "h1"]]));
  });

  it("offers servers to connect when the only one it could go through is gone", async () => {
    const s = await openShare({ hosts: [HOST] });
    s.state.hosts = [];
    await s.changed();
    expect(screen.queryByTestId("share-send")).toBeNull();
    expect(screen.getByTestId("share-connect-source")).toBeTruthy();
  });

  it("sends a typed @handle through the server you choose after it", async () => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    await type("@mai");
    await fireEvent.press(await screen.findByRole("tab", { name: "Club" }));
    await press("share-send");
    await waitFor(() => expect(bodies(s.calls("copy-send"))).toEqual([expect.objectContaining({ to: "@mai", host_id: "h2" })]));
  });

  it("waits with an email address until the server said who can open an invite, and warns when anybody can", async () => {
    const answer = held<object>();
    const s = await openShare({ over: { "share-host-can": () => answer.promise } });
    await type("@mai");
    expect(off("share-send")).toBe(false);
    await type("mai@example.com");
    expect(off("share-send")).toBe(true);
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    expect(s.calls("copy-send")).toEqual([]);
    await act(async () => answer.resolve({ ...CAN, match_email: false }));
    expect(screen.getByText(/^Work is an older server: anyone with the invite link/)).toBeTruthy();
    expect(off("share-send")).toBe(false);
  });

  it("says nothing of it for a server whose invites are for one address", async () => {
    await openShare();
    await type("mai@example.com");
    await waitFor(() => expect(off("share-send")).toBe(false));
    expect(screen.queryByText(/older server/)).toBeNull();
  });

  it("says why an email address can't go yet when the server can't be asked, and asks again", async () => {
    let down = true;
    await openShare({ over: { "share-host-can": () => (down ? lost() : CAN) } });
    await type("mai@example.com");
    expect(await screen.findByTestId("host-can-error")).toBeTruthy();
    expect(off("share-send")).toBe(true);
    down = false;
    await press("host-can-again");
    await waitFor(() => expect(off("share-send")).toBe(false));
    expect(screen.queryByTestId("host-can-error")).toBeNull();
  });

  it("says that no email went out when the server sends none", async () => {
    await openShare({ mode: "public", over: { "copy-send": () => ({ ...SENT, no_mail: true }) } });
    await type("@mai");
    await press("share-send");
    await waitFor(() => expect(screen.getByTestId("share-said")).toHaveTextContent(/^Sent to @mai\. No email sent/));
  });

  it("says which of the versions it is when it is not the newest", async () => {
    await openShare({ version: 1 });
    expect(screen.getByText(/^They get a read-only copy of version 1 of 3\. Later changes/)).toBeTruthy();
    await tab("Publish");
    expect(screen.getByText(/^Anyone with the link can view version 1 of 3 without signing in\./)).toBeTruthy();
  });
});

describe("your @name in Share", () => {
  const kept = (name: string) => ({
    handle: "",
    people_field: "everybody",
    suggested: name,
    suggested_from: "email",
    contacts: [],
    blocked: [],
  });

  it("is said before a copy goes out and goes with it, and people are offered while you type", async () => {
    const s = await openShare({
      mode: "public",
      hosts: [],
      over: {
        people: () => kept("long.dinh"),
        "people-find": () => ({ people: [{ id: "o_bao", handle: "bao.tran", name: "Bao Tran", server: "" }] }),
      },
    });
    expect(await screen.findByText("They will see you as @long.dinh")).toBeTruthy();
    await fireEvent(screen.getByTestId("share-to"), "focus");
    await type("ba");
    await fireEvent.press(await screen.findByTestId("offer-bao.tran"));
    await press("share-send");
    await waitFor(() => expect(bodies(s.calls("copy-send"))).toEqual([expect.objectContaining({ to: "@bao.tran", as: "long.dinh" })]));
    await waitFor(() => expect(screen.queryByTestId("seen-as")).toBeNull());
  });

  it("is the one of the source the page is on, and nobody is told under another one", async () => {
    let name = "long.two";
    const s = await openShare({
      copies: [PAGE],
      over: {
        "share-host-handle": () => ({ suggested: name, server: "work.test" }),
        "publish-tell": (o) => {
          if (name === "long.3") return { to: "@mai", state: "sent", as: o };
          name = "long.3";
          throw new ApiError("conflict", "not yours", 409, undefined, undefined, { reason: "handle_changed" });
        },
      },
    });
    await tab("Publish");
    expect(await screen.findByText("They will see you as @long.two on work.test")).toBeTruthy();
    await type("@mai");
    await press("page-tell");
    expect(await screen.findByText(/^@long\.two is not yours any more/)).toBeTruthy();
    expect(screen.getByText("They will see you as @long.3 on work.test")).toBeTruthy();
    // Said once, at the name.
    expect(screen.queryByTestId("publish-error")).toBeNull();
    await press("page-tell");
    await waitFor(() => expect(bodies(s.calls("publish-tell")).map((b) => (b as { as: string }).as)).toEqual(["long.two", "long.3"]));
  });
});

describe("telling people", () => {
  it("stops telling people when the page server disappears between replies", async () => {
    const answer = held<void>();
    const s = await openShare({ hosts: [HOST, CLUB], over: { "publish-tell": () => answer.promise.then(() => ({})) } });
    await tab("Publish");
    await screen.findByTestId("share-to");
    await type("@mai, @bao,");
    await press("page-tell");
    await waitFor(() => expect(s.calls("publish-tell")).toHaveLength(1));
    s.state.hosts = [CLUB];
    await s.changed();
    await act(async () => answer.resolve());
    expect(bodies(s.calls("publish-tell")).map((b) => b.to)).toEqual(["@mai"]);
  });

  it("tells those who were in the field at the press, not who is typed while it publishes", async () => {
    const made = held<SentCopy>();
    const s = await openShare({ over: { "copy-publish": () => made.promise } });
    await tab("Publish");
    await screen.findByTestId("share-to");
    await type("@mai");
    await press("page-tell");
    await type("@thu,");
    await act(async () => made.resolve(PAGE));
    await waitFor(() => expect(bodies(s.calls("publish-tell"))).toEqual([{ to: "@mai", as: "long" }]));
    expect(screen.getByText("@thu on Work")).toBeTruthy();
  });

  it("publishes nothing when nobody in the field can be told", async () => {
    const s = await openShare();
    await tab("Publish");
    await screen.findByTestId("share-to");
    await type("lan khach hang");
    await press("page-tell");
    expect(s.calls("copy-publish")).toEqual([]);
  });

  it("offers the people of this server only for a page on this server", async () => {
    await openShare({ mode: "public", hosts: [] });
    await tab("Publish");
    expect(await screen.findByRole("button", { name: "Add @mai" })).toBeTruthy();
    await screen.unmount();
    // A page on another server, then a source of your own, where nobody else is.
    await openShare({ mode: "public", copies: [PAGE] });
    await screen.findByRole("button", { name: "Add @mai" });
    await tab("Publish");
    await screen.findByTestId("share-to");
    await act(async () => undefined);
    expect(screen.queryByRole("button", { name: "Add @mai" })).toBeNull();
    await screen.unmount();
    await openShare();
    await tab("Publish");
    await screen.findByTestId("share-to");
    await act(async () => undefined);
    expect(screen.queryByRole("button", { name: "Add @mai" })).toBeNull();
  });

  it("has each @handle looked at again when the page will be on another server", async () => {
    await openShare({ mode: "public" });
    await tab("Publish");
    await fireEvent.press(await screen.findByRole("button", { name: "Add @mai" }));
    await press("page-change");
    await fireEvent.press(screen.getByRole("radio", { name: "Work, cz.work.test" }));
    await press("choices-done");
    expect(await screen.findByText("On Work this could be someone else. Press to check.")).toBeTruthy();
  });

  it("says before it publishes when more are in the field than can still be told", async () => {
    await openShare({
      mode: "public",
      hosts: [],
      over: { "artifact-copies": () => ({ copies: [], left: { copies: 0, invites: 0 } }) },
    });
    await tab("Publish");
    await screen.findByTestId("share-to");
    await type("thu@example.com");
    expect(screen.getByText(/^Hourly limit reached. Try again later\./)).toBeTruthy();
  });

  it("keeps the shape of its buttons when the press publishes", async () => {
    await openShare();
    await tab("Publish");
    await screen.findByTestId("page-tell");
    const looks = () => ["page-buttons", "page-tell", "page-copy"].map((id) => layout(id));
    const before = looks();
    await press("page-copy");
    expect(await screen.findByText("Version 3 is public")).toBeTruthy();
    expect(looks()).toEqual(before);
  });

  it("keeps the field and both buttons when the first page makes this server a place", async () => {
    const answer = held<object>();
    const page = { ...PAGE, host_id: "h_self", link: "https://cadenza.test/p/x" };
    const s = await openShare({
      mode: "public",
      hosts: [],
      over: {
        "share-host-can": () => answer.promise,
        "share-host-here": () => {
          s.state.hosts = [{ ...HOST, id: "h_self", url: "https://cadenza.test" }];
          return s.state.hosts[0];
        },
        "copy-publish": () => {
          s.state.copies = [page];
          return page;
        },
      },
    });
    await tab("Publish");
    await screen.findByTestId("page-tell");
    await press("page-copy");
    expect(await screen.findByText("Version 3 is public")).toBeTruthy();
    expect(s.calls("share-host-can")).toHaveLength(1);
    expect(screen.queryByTestId("page-tell")).toBeTruthy();
    expect(screen.queryByTestId("share-to")).toBeTruthy();
    await act(async () => answer.resolve(CAN));
  });
});

describe("a page just made or changed", () => {
  it("is still the one in force after a look at the other tab, before the list has it", async () => {
    const s = await openShare();
    const list = held<void>();
    s.state.wait = list.promise;
    await tab("Publish");
    await press("page-copy");
    expect(await screen.findByText("Version 3 is public")).toBeTruthy();
    await tab("Send a copy");
    await tab("Publish");
    expect(screen.getByText("Version 3 is public")).toBeTruthy();
    await press("page-copy");
    expect(s.calls("copy-publish")).toHaveLength(1);
    await press("public-pages");
    // Unpublished before the list ever had it: it doesn't stay.
    await press("page-n0");
    await press("page-unpublish");
    await press("page-yes");
    expect(await screen.findByRole("header", { name: "Public pages" })).toBeTruthy();
    expect(screen.queryByTestId("page-n0")).toBeNull();
    await act(async () => list.resolve());
    expect(screen.queryByTestId("page-n0")).toBeNull();
  });

  it("shows the new link at once, and nowhere the old one", async () => {
    const s = await openShare({ copies: [PAGE] });
    const list = held<void>();
    await tab("Publish");
    await press("public-pages");
    await press("page-c1");
    await fireEvent.press(await screen.findByTestId("page-renew"));
    s.state.wait = list.promise;
    await press("page-yes");
    expect(await screen.findByText("cz.work.test/p/other")).toBeTruthy();
    await press("sheet-back");
    await fireEvent.press(screen.getByRole("button", { name: /^Copy: Page on Work/ }));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cz.work.test/p/other"));
    await act(async () => list.resolve());
  });

  it("can be put right with the next Done when only a part of Change was saved", async () => {
    const s = await openShare({ copies: [{ ...PAGE, name: "Old" }], over: { "copy-sync": lost } });
    await tab("Publish");
    await press("page-change");
    await fireEvent.changeText(screen.getByTestId("page-name"), "New");
    await press("page-sync");
    await press("page-save");
    expect(await screen.findByTestId("page-error")).toBeTruthy();
    await fireEvent.changeText(screen.getByTestId("page-name"), "Old");
    await press("page-sync");
    await press("page-save");
    await waitFor(() => expect(bodies(s.calls("copy-set"))).toEqual([{ name: "New" }, { name: "Old" }]));
  });

  it("is finished after a newer one that is as unconfirmed and has the same name", async () => {
    const copies = [1, 2].map((n): SentCopy => ({ ...PAGE, id: `c${n}`, version: n, created_at: n, state: "unconfirmed", link: "" }));
    await openShare({ copies });
    await tab("Publish");
    await press("public-pages");
    await press("page-c1");
    expect(screen.queryByTestId("page-again")).toBeNull();
    expect(screen.getByText(/^A newer page with the same name on the same server/)).toBeTruthy();
    await press("sheet-back");
    await press("page-c2");
    expect(screen.getByTestId("page-again")).toBeTruthy();
  });
});

describe("a page that ends while Share is open", () => {
  it("is not called public from that moment on", async () => {
    jest.useFakeTimers();
    await openShare({ copies: [{ ...PAGE, ends_at: Date.now() + 60_000 }] });
    await tab("Publish");
    expect(screen.getByText("Version 3 is public")).toBeTruthy();
    await act(() => jest.advanceTimersByTimeAsync(60_001));
    expect(screen.queryByText("Version 3 is public")).toBeNull();
    expect(screen.getByText("Publish and copy link")).toBeTruthy();
  });

  it("never has a press meant for Copy link publish another page", async () => {
    await withClock(async (later) => {
      const s = await openShare({ copies: [{ ...PAGE, ends_at: Date.now() + 60_000 }] });
      await tab("Publish");
      later(1000);
      // The phone slept through the end: no timer ran.
      later(60_000);
      await tap(screen.getByTestId("page-copy"));
      expect(Clipboard.setStringAsync).not.toHaveBeenCalled();
      expect(screen.getByText("Publish and copy link")).toBeTruthy();
      // The second tap of a double tap lands on the new button.
      later(300);
      await tap(screen.getByTestId("page-copy"));
      expect(s.calls("copy-publish")).toEqual([]);
      later(200);
      await tap(screen.getByTestId("page-copy"));
      await waitFor(() => expect(s.calls("copy-publish")).toHaveLength(1));
    });
  });
});

describe("what a page's server can do", () => {
  it("is known before a switch, a link reset or an expiry is offered; Unpublish is always there", async () => {
    const answer = held<object>();
    await openShare({ copies: [PAGE], over: { "share-host-can": () => answer.promise } });
    await tab("Publish");
    await press("public-pages");
    await press("page-c1");
    for (const id of ["page-switch", "page-renew"]) expect(screen.queryByTestId(id)).toBeNull();
    expect(screen.queryByText(/can't end or switch off/)).toBeNull();
    expect(screen.getByTestId("page-unpublish")).toBeTruthy();
    await press("page-change");
    expect(screen.getByRole("tab", { name: "7 days" }).props.accessibilityState.disabled).toBe(true);
    await act(async () => answer.resolve(CAN));
    expect(screen.getByRole("tab", { name: "7 days" }).props.accessibilityState.disabled).toBeFalsy();
    await press("sheet-back");
    for (const id of ["page-switch", "page-renew"]) expect(screen.getByTestId(id)).toBeTruthy();
  });

  it("is still known in the next step, while it is asked again", async () => {
    let asked = 0;
    const never = held<object>();
    await openShare({ over: { "share-host-can": () => (asked++ ? never.promise : CAN) } });
    await tab("Publish");
    await screen.findByTestId("page-tell");
    await press("page-change");
    expect(asked).toBeGreaterThan(1);
    expect(screen.getByRole("tab", { name: "7 days" }).props.accessibilityState.disabled).toBeFalsy();
  });

  it("is asked again after a failure, with the reason in sight", async () => {
    let down = true;
    await openShare({ copies: [PAGE], over: { "share-host-can": () => (down ? lost() : CAN) } });
    await tab("Publish");
    await press("public-pages");
    await press("page-c1");
    expect(await screen.findByTestId("host-can-error")).toBeTruthy();
    down = false;
    await press("host-can-again");
    expect(await screen.findByTestId("page-switch")).toBeTruthy();
  });

  it("is known before a page to come gets an end", async () => {
    const answer = held<object>();
    await openShare({ over: { "share-host-can": () => answer.promise } });
    await tab("Publish");
    await press("page-change");
    expect(screen.getByRole("tab", { name: "7 days" }).props.accessibilityState.disabled).toBe(true);
    await act(async () => answer.resolve(CAN));
    await fireEvent.press(screen.getByRole("tab", { name: "7 days" }));
    await press("choices-done");
    expect(screen.getByText("Expires in 7 days")).toBeTruthy();
  });
});

describe("the sheet itself", () => {
  it("stays the new Share, with who is in the field, when only the answer about the server is lost", async () => {
    let fail = false;
    const s = await openShare({
      over: { version: () => (fail ? lost() : { mode: "local", features: ["several-links", "give"] }) },
    });
    await type("@mai,");
    fail = true;
    await s.changed();
    expect(s.calls("version").length).toBeGreaterThan(1);
    expect(screen.getByRole("tab", { name: "Publish" })).toBeTruthy();
    expect(screen.getByText("@mai on Work")).toBeTruthy();
  });

  it("keeps room for what it says, so no button moves under a second tap", async () => {
    await openShare({ copies: [PAGE] });
    await tab("Publish");
    const room = () => screen.getByTestId("share-said-room", { includeHiddenElements: true });
    // Empty, it is as high as one line and a screen reader passes over it.
    expect(room().children).toHaveLength(1);
    expect(screen.queryByTestId("share-said-room")).toBeNull();
    await press("page-copy");
    expect(await screen.findByTestId("share-said")).toHaveTextContent("Link copied");
    expect(room()).toHaveTextContent("Link copied");
  });

  it("says what a press did also in the Share of an older server", async () => {
    await openShare({ features: [] });
    await type("@thu");
    await press("share-send");
    expect(await screen.findByTestId("share-said")).toHaveTextContent("Sent to @thu");
  });
});

describe("a new page goes where it was meant to go", () => {
  const published = (s: Awaited<ReturnType<typeof openShare>>) => bodies(s.calls("copy-publish")).map((b) => b.host_id);
  const nothingToPress = () => {
    expect(screen.getByText("The server you chose is not connected any more. Choose another one.")).toBeTruthy();
    expect(screen.queryByTestId("page-copy")).toBeNull();
    expect(screen.queryByTestId("page-tell")).toBeNull();
  };

  it("asks when the server it starts with is gone, also when that is back, and publishes on the one you choose", async () => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    await tab("Publish");
    expect(await screen.findByTestId("page-copy")).toBeTruthy();
    s.state.hosts = [CLUB];
    await s.changed();
    nothingToPress();
    s.state.hosts = [HOST, CLUB];
    await s.changed();
    nothingToPress();
    await fireEvent.press(screen.getByRole("radio", { name: "Club, club.test" }));
    await press("page-copy");
    await waitFor(() => expect(published(s)).toEqual(["h2"]));
  });

  it("asks when the server you chose is gone", async () => {
    const s = await openShare({ hosts: [HOST, CLUB] });
    await tab("Publish");
    await press("page-change");
    await fireEvent.press(screen.getByRole("radio", { name: "Club, club.test" }));
    await press("choices-done");
    s.state.hosts = [HOST];
    await s.changed();
    nothingToPress();
    expect(s.calls("copy-publish")).toEqual([]);
  });

  it("stays where it is when another server comes before it", async () => {
    const s = await openShare({ hosts: [HOST] });
    await tab("Publish");
    s.state.hosts = [CLUB, HOST];
    await s.changed();
    await press("page-copy");
    await waitFor(() => expect(published(s)).toEqual([HOST.id]));
  });
});
