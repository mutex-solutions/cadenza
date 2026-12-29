import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { ApiError } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { screenReaderProblems } from "../../test/a11y";
import { held, HOST, openShare as open, PAGE, press, SENT, tab } from "../../test/share";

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

const DAY = 86_400_000;
const ID = expect.any(String);

describe("Share, Send a copy", () => {
  it("has Send a copy and Publish, no Share, and says that the copy does not change", async () => {
    await open();
    expect(screen.getByRole("tab", { name: "Send a copy" }).props.accessibilityState.selected).toBe(true);
    expect(screen.queryByRole("tab", { name: "Share" })).toBeNull();
    expect(screen.getByRole("header", { name: "Offer for Lan" })).toBeTruthy();
    expect(screen.getByText("They get a read-only copy of version 3. Later changes aren't sent automatically.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("sends to somebody from before with two taps", async () => {
    const s = await open({ mode: "public" });
    await fireEvent.press(await screen.findByRole("button", { name: "Add @mai" }));
    expect(screen.queryByRole("button", { name: "Add @mai" })).toBeNull();
    await press("share-send");
    await waitFor(() => expect(s.calls("copy-send")).toEqual([{ params: { id: "t1" }, body: { to: "@mai", version: 3, send_id: ID } }]));
  });

  it("keeps who is in the field while you look at the other tab", async () => {
    await open();
    await fireEvent.changeText(screen.getByTestId("share-to"), "@bao,");
    await tab("Publish");
    expect(screen.queryByText("@bao on Work")).toBeNull();
    await tab("Send a copy");
    expect(screen.getByText("@bao on Work")).toBeTruthy();
  });

  it("opens the copies people have from one row, and Back returns", async () => {
    await open({ copies: [SENT] });
    expect(screen.getByText("To @thu · version 3")).toBeTruthy();
    await press("copies-sent");
    expect(screen.getByRole("header", { name: "Copies sent" })).toBeTruthy();
    expect(screen.getByTestId("share-person-c9")).toBeTruthy();
    await press("sheet-back");
    expect(screen.getByRole("tab", { name: "Publish" })).toBeTruthy();
  });
});

describe("Share, Publish", () => {
  it("publishes with one press and copies the link", async () => {
    const s = await open();
    await tab("Publish");
    expect(screen.getByText("Never expires")).toBeTruthy();
    await press("page-copy");
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cz.work.test/p/new"));
    expect(s.calls("copy-publish")).toHaveLength(1);
    expect(await screen.findByText("Version 3 is public")).toBeTruthy();
    await press("page-copy");
    expect(s.calls("copy-publish")).toHaveLength(1);
  });

  it("publishes with the end and the name chosen under Change", async () => {
    const s = await open();
    await tab("Publish");
    await press("page-change");
    await fireEvent.press(screen.getByRole("tab", { name: "7 days" }));
    await fireEvent.changeText(screen.getByTestId("page-name"), "Customer");
    expect(screenReaderProblems()).toEqual([]);
    await press("choices-done");
    expect(screen.getByText("Expires in 7 days")).toBeTruthy();
    const before = Date.now();
    await press("page-copy");
    await waitFor(() => expect(s.calls("copy-publish")).toHaveLength(1));
    const { body } = s.calls("copy-publish")[0] as { body: { name: string; ends_at: number } };
    expect(body.name).toBe("Customer");
    expect(body.ends_at).toBeGreaterThanOrEqual(before + 7 * DAY);
    expect(body.ends_at).toBeLessThan(before + 8 * DAY);
  });

  it("asks for the same page again after an answer that got lost", async () => {
    const ids: string[] = [];
    await open({
      over: {
        "copy-publish": (o) => {
          ids.push((o as { body: { send_id: string } }).body.send_id);
          throw new ApiError("offline", "No connection", 0);
        },
      },
    });
    await tab("Publish");
    await press("page-copy");
    expect(await screen.findByTestId("publish-error")).toBeTruthy();
    await press("page-copy");
    await waitFor(() => expect(ids).toHaveLength(2));
    expect(ids[1]).toBe(ids[0]);
  });

  it("publishes first when people are told and there is no page, and then tells them", async () => {
    const s = await open();
    await tab("Publish");
    await fireEvent.changeText(await screen.findByTestId("share-to"), "@mai, thu@example.com,");
    expect(screen.getByRole("button", { name: "Publish and send" })).toBeTruthy();
    await press("page-tell");
    await waitFor(() => expect(s.calls("publish-tell")).toHaveLength(2));
    expect(s.calls("copy-publish")).toHaveLength(1);
    expect(s.calls("publish-tell").map((o) => (o as { body: { to: string } }).body.to)).toEqual(["@mai", "thu@example.com"]);
  });

  it("has Never chosen for a page without an end, and saving that alone changes nothing", async () => {
    const s = await open({ copies: [PAGE] });
    await tab("Publish");
    await press("page-change");
    await waitFor(() => expect(screen.getByRole("tab", { name: "Never" })).toBeSelected());
    expect(screen.getByText("Open until you turn it off.")).toBeTruthy();
    expect(screen.queryByText(/After that, no one can open it/)).toBeNull();
    await press("page-save");
    expect(s.calls("copy-set")).toEqual([]);
  });

  it("changes the page in force, and makes no other", async () => {
    const s = await open({ copies: [{ ...PAGE, behind: 1 }] });
    await tab("Publish");
    expect(screen.getByText(/You are at version 4\./)).toBeTruthy();
    await press("page-change");
    await fireEvent.press(screen.getByRole("tab", { name: "1 day" }));
    await press("page-save");
    await waitFor(() =>
      expect(s.calls("copy-set")).toEqual([{ params: { id: "c1" }, body: { ends_at: expect.any(Number), ends_in_days: 1 } }]),
    );
    expect(await screen.findByText("Expires in 1 day")).toBeTruthy();
    expect(screen.getByRole("tab", { name: "Publish" })).toBeTruthy();
    expect(s.calls("copy-publish")).toEqual([]);
  });

  it("offers to connect a place where no page can live yet", async () => {
    await open({ hosts: [] });
    await tab("Publish");
    expect(screen.getByTestId("share-connect-hosted")).toBeTruthy();
    expect(screen.queryByTestId("page-copy")).toBeNull();
  });

  it("still leads to the pages there are when no place is connected any more", async () => {
    await open({ hosts: [], copies: [PAGE] });
    await tab("Publish");
    expect(screen.getByTestId("share-connect-hosted")).toBeTruthy();
    await press("public-pages");
    await press("page-c1");
    expect(screen.getByTestId("page-unpublish")).toBeTruthy();
  });

  it("does not offer to tell people where the page's server can't", async () => {
    const answer = held<object>();
    await open({ over: { "share-host-can": () => answer.promise } });
    await tab("Publish");
    // Not before it is known either.
    expect(screen.queryByTestId("page-tell")).toBeNull();
    expect(screen.queryByTestId("share-to")).toBeNull();
    await act(async () => answer.resolve({ set_pages: true, tell: false, match_email: false }));
    expect(screen.queryByTestId("page-tell")).toBeNull();
    expect(screen.getByTestId("page-copy")).toBeTruthy();
  });
});

describe("Share, the public pages", () => {
  const OFF = { ...PAGE, id: "c2", name: "Partners", off: true, created_at: 9 };
  const ENDED = { ...PAGE, id: "c3", name: "Sales", ended: true, ends_at: 1, created_at: 8 };
  async function toPages(copies: SentCopy[] = [OFF, ENDED, { ...PAGE, name: "Customer" }]) {
    const s = await open({ copies });
    await tab("Publish");
    await press("public-pages");
    return s;
  }

  it("lists them with the open ones first, a word of state for the others and Copy on the open ones", async () => {
    await toPages();
    expect(screen.getAllByTestId(/^page-c\d$/).map((r) => r.props.testID)).toEqual(["page-c1", "page-c2", "page-c3"]);
    expect(screen.getByText("Off")).toBeTruthy();
    expect(screen.getByText("Expired")).toBeTruthy();
    expect(screen.getAllByText("Copy")).toHaveLength(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says in the sheet what a press did: the app's own message lies under it", async () => {
    await open({ copies: [PAGE], over: { "publish-tell": () => ({ to: "@mai", state: "sent", no_mail: true }) } });
    await fireEvent.press(await screen.findByText("Publish"));
    await fireEvent.press(await screen.findByTestId("page-copy"));
    expect(await screen.findByTestId("share-said")).toHaveTextContent("Link copied");
    await fireEvent.changeText(await screen.findByTestId("share-to"), "@mai");
    await fireEvent.press(screen.getByTestId("page-tell"));
    await waitFor(() =>
      expect(screen.getByTestId("share-said")).toHaveTextContent("Sent to @mai. No email sent: this server doesn't send email"),
    );
    // On one page too, which is a step with a sheet of its own.
    await fireEvent.press(screen.getByTestId("public-pages"));
    await fireEvent.press(await screen.findByTestId("page-c1"));
    await fireEvent.press(await screen.findByTestId("page-switch"));
    await fireEvent.press(screen.getByRole("button", { name: /^Copy: Page on Work/ }));
    await waitFor(() => expect(screen.getByTestId("share-said")).toHaveTextContent("Link copied"));
  });

  it("says which place a copy goes through, and asks only when there are several", async () => {
    await open();
    expect(await screen.findByText("Via Work. New recipients need to accept first.")).toBeTruthy();
    expect(screen.queryByTestId("share-via")).toBeNull();
    await screen.unmount();
    await open({ hosts: [HOST, { ...HOST, id: "h2", name: "Club", url: "https://club.test" }] });
    expect(await screen.findByTestId("share-via")).toBeTruthy();
    expect(screen.queryByText(/^Via /)).toBeNull();
  });

  it("names the place on Publish only when there are several, and offers no connecting among the choices", async () => {
    await open({ copies: [PAGE] });
    await tab("Publish");
    expect(screen.queryByText(/on Work/)).toBeNull();
    // The private link is not among what makes things public.
    expect(screen.queryByText("Link for people with access")).toBeNull();
    await screen.unmount();
    await open();
    await tab("Publish");
    await press("page-change");
    expect(screen.queryByTestId("page-places")).toBeNull();
    expect(screen.queryByTestId("share-connect-hosted")).toBeNull();
    await screen.unmount();
    await open({ hosts: [HOST, { ...HOST, id: "h2", name: "Club", url: "https://club.test" }], copies: [PAGE] });
    await tab("Publish");
    expect(screen.getByText("on Work · Doesn't update")).toBeTruthy();
  });

  it("puts the version before the name of the page, and lists each page on one line", async () => {
    await toPages([{ ...PAGE, name: "Customer" }]);
    expect(screen.getByText("Customer").props.numberOfLines).toBe(1);
    await press("sheet-back");
    expect(screen.getByText("Version 3 is public")).toBeTruthy();
    expect(screen.getByText("“Customer”")).toBeTruthy();
  });

  it("makes another page only with New page", async () => {
    const s = await toPages();
    await press("page-new");
    await press("page-copy");
    await waitFor(() => expect(s.calls("copy-publish")).toHaveLength(1));
    expect(await screen.findByTestId("page-switch")).toBeTruthy();
  });

  // A page is in force on Work; the new one goes to Club, whose people are others.
  const CLUB: ShareHost = { ...HOST, id: "h2", name: "Club", url: "https://club.test" };
  async function toNewOnClub(over: Record<string, (o: unknown) => unknown> = {}) {
    const s = await open({ hosts: [HOST, CLUB], copies: [PAGE], over });
    await tab("Publish");
    await fireEvent.changeText(await screen.findByTestId("share-to"), "@bao,");
    await press("public-pages");
    await press("page-new");
    await press("page-change");
    await fireEvent.press(screen.getByRole("radio", { name: "Club, club.test" }));
    await press("choices-done");
    return s;
  }

  it("tells people about another page, on the place chosen for it", async () => {
    const s = await toNewOnClub();
    const field = await screen.findByTestId("share-to");
    // Who is in the field of the page in force is not told about this one.
    expect(screen.queryByText("@bao")).toBeNull();
    await fireEvent.changeText(field, "@mai,");
    expect(screen.getByRole("button", { name: "Publish and send" })).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await press("page-tell");
    await waitFor(() => expect(s.calls("publish-tell")).toHaveLength(1));
    const { body } = s.calls("copy-publish")[0] as { body: { host_id: string } };
    expect(body.host_id).toBe("h2");
    expect(s.calls("publish-tell")).toEqual([{ params: { id: "n1" }, body: expect.objectContaining({ to: "@mai" }) }]);
    // Then the page itself, as after Copy.
    expect(await screen.findByTestId("page-switch")).toBeTruthy();
  });

  it("keeps who was not told beside the new page, and makes no other to try again", async () => {
    let refuse = true;
    const s = await toNewOnClub({
      "publish-tell": () => {
        if (refuse) throw new ApiError("not_found", "Nobody has this handle", 404);
        return { to: "@mai", state: "sent" };
      },
    });
    await fireEvent.changeText(await screen.findByTestId("share-to"), "@mai,");
    await press("page-tell");
    expect(await screen.findByTestId("publish-error")).toBeTruthy();
    expect(screen.getByText("@mai")).toBeTruthy();
    refuse = false;
    await press("page-tell");
    expect(await screen.findByTestId("page-switch")).toBeTruthy();
    expect(s.calls("copy-publish")).toHaveLength(1);
    expect(s.calls("publish-tell").map((o) => (o as { params: { id: string } }).params.id)).toEqual(["n1", "n1"]);
  });

  it("offers to tell people once a server that could not be asked answers", async () => {
    let up = false;
    await open({
      over: {
        "share-host-can": () => {
          if (!up) throw new ApiError("unavailable", "starting", 503);
          return { set_pages: true, tell: true, match_email: true };
        },
      },
    });
    jest.useFakeTimers();
    await tab("Publish");
    await act(async () => void (await jest.advanceTimersByTimeAsync(0)));
    expect(screen.queryByTestId("page-tell")).toBeNull();
    up = true;
    await act(async () => void (await jest.advanceTimersByTimeAsync(2000)));
    jest.useRealTimers();
    expect(screen.getByTestId("page-tell")).toBeTruthy();
  });

  it("switches a page off and on again, with the same link", async () => {
    const s = await toPages();
    await press("page-c1");
    expect(screen.getByRole("header", { name: "Customer" })).toBeTruthy();
    await press("page-switch");
    await waitFor(() => expect(screen.getByTestId("page-switch").props.accessibilityState.checked).toBe(false));
    await press("page-switch");
    await waitFor(() => expect(screen.getByTestId("page-switch").props.accessibilityState.checked).toBe(true));
    expect(s.calls("copy-set").map((o) => (o as { body: object }).body)).toEqual([{ on: false }, { on: true }]);
    expect(screen.getByText("cz.work.test/p/offer")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("asks before resetting a link, then shows the new one", async () => {
    const s = await toPages();
    await press("page-c1");
    await press("page-renew");
    expect(s.calls("copy-renew")).toEqual([]);
    expect(screen.getByRole("header", { name: "Reset this link?" })).toBeTruthy();
    expect(screen.getByText("Customer").props.numberOfLines).toBeUndefined();
    await press("page-yes");
    expect(await screen.findByText("cz.work.test/p/other")).toBeTruthy();
    expect(s.calls("copy-renew")).toEqual([{ params: { id: "c1" }, body: { link: PAGE.link } }]);
  });

  it("asks before Unpublish, and then leads back to the list", async () => {
    const s = await toPages();
    await press("page-c1");
    await press("page-unpublish");
    await press("page-no");
    expect(s.calls("copy-remove")).toEqual([]);
    await press("page-unpublish");
    await press("page-yes");
    expect(await screen.findByRole("header", { name: "Public pages" })).toBeTruthy();
    expect(screen.queryByTestId("page-c1")).toBeNull();
  });

  it("Android's Back goes one step back before it closes Share", async () => {
    const s = await toPages();
    await press("page-c1");
    const back = () => fireEvent(screen.getByTestId("share-sheet-root").parent!, "requestClose");
    await back();
    expect(screen.getByRole("header", { name: "Public pages" })).toBeTruthy();
    await back();
    expect(s.onClose).not.toHaveBeenCalled();
    await back();
    expect(s.onClose).toHaveBeenCalledTimes(1);
  });

  it("offers neither switch nor end on a server that can't, and says that Unpublish works", async () => {
    await open({ copies: [PAGE], can: { set_pages: false, tell: false, match_email: false } });
    await tab("Publish");
    await press("public-pages");
    await press("page-c1");
    expect(await screen.findByText("This server can't expire or turn off a page. You can still unpublish.")).toBeTruthy();
    expect(screen.queryByTestId("page-switch")).toBeNull();
    expect(screen.queryByTestId("page-renew")).toBeNull();
    expect(screen.getByTestId("page-unpublish")).toBeTruthy();
  });

  it("never takes a page on a server that is not connected any more for the one in force, and only unpublishes it", async () => {
    await open({ copies: [{ ...PAGE, host_id: "gone", host: "Old place" }] });
    await tab("Publish");
    expect(screen.getByText("Publish and copy link")).toBeTruthy();
    await press("public-pages");
    await press("page-c1");
    expect(screen.getByText("Old place is not connected any more.")).toBeTruthy();
    expect(screen.queryByTestId("page-switch")).toBeNull();
    expect(screen.queryByTestId("page-renew")).toBeNull();
    // Nothing it can press takes the page down, so nothing says Unpublish.
    expect(screen.queryByText("Unpublish")).toBeNull();
    await press("page-unpublish");
    expect(screen.getByRole("header", { name: "Remove from the list?" })).toBeTruthy();
    expect(screen.getByText(/this won't unpublish the page/)).toBeTruthy();
    expect(screen.getByRole("button", { name: "Remove from this list" })).toBeTruthy();
  });

  it("sends no end to a server that can't end a page, whatever was chosen for another place", async () => {
    const OLD: ShareHost = { ...HOST, id: "h2", name: "Old", url: "https://old.test" };
    const s = await open({
      hosts: [HOST, OLD],
      over: {
        "share-host-can": (o) => ({ set_pages: (o as { params: { id: string } }).params.id === "h1", tell: true, match_email: true }),
      },
    });
    await tab("Publish");
    await press("page-change");
    await fireEvent.press(screen.getByRole("tab", { name: "7 days" }));
    await fireEvent.press(screen.getByRole("radio", { name: "Old, old.test" }));
    expect(await screen.findByText("This server can't expire or turn off a page. You can still unpublish.")).toBeTruthy();
    await press("choices-done");
    expect(await screen.findByText("Never expires")).toBeTruthy();
    await press("page-copy");
    await waitFor(() => expect(s.calls("copy-publish")).toHaveLength(1));
    const { body } = s.calls("copy-publish")[0] as { body: { host_id: string; ends_at?: number } };
    expect([body.host_id, body.ends_at]).toEqual(["h2", undefined]);
  });

  it("leaves a page an admin took down only to be unpublished", async () => {
    await toPages([{ ...PAGE, state: "taken_down" }]);
    await press("page-c1");
    expect(screen.queryByTestId("page-switch")).toBeNull();
    expect(screen.queryByTestId("page-change")).toBeNull();
    expect(screen.getByTestId("page-unpublish")).toBeTruthy();
  });
});

it("explains whose words will go public when resuming a paused page", async () => {
  await open({ copies: [{ ...PAGE, sync_paused: true }] });
  await tab("Publish");
  await press("page-change");
  await press("page-sync");
  expect(screen.queryAllByText(/their edits go there too/i)).toHaveLength(1);
});
