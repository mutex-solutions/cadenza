import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { ApiError } from "@cadenza/app-transport";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import type { Shell } from "../../app/shell";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, fakeShell, renderInApp } from "../../test/artifact";
import { ShareSheet } from "../artifact/ShareSheet";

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
const HOST: ShareHost = {
  id: "h1",
  name: "Work",
  url: "https://cz.work.test",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
};
const PAGE: SentCopy = {
  id: "c1",
  artifact_id: "t1",
  title: "Offer",
  audience: "public",
  host_id: "h1",
  host: "Work",
  link: "https://cz.work.test/p/offer",
  version: 3,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 5,
  updated_at: 5,
};
const SENT: SentCopy = {
  ...PAGE,
  id: "c9",
  audience: "person",
  to: "@thu",
  link: undefined,
  host_id: undefined,
  host: undefined,
  state: "opened",
};

interface World {
  hosts?: ShareHost[];
  copies?: SentCopy[];
  can?: { set_pages: boolean; tell: boolean; match_email: boolean };
  features?: string[];
  mode?: string;
  over?: Record<string, (o: unknown) => unknown>;
}

/** Share on a server that keeps what is published and set. */
async function open({ hosts = [HOST], copies = [], can, features = ["several-links", "give"], mode = "local", over = {} }: World = {}) {
  const state = { copies };
  const id = (o: unknown) => (o as { params: { id: string } }).params.id;
  const body = (o: unknown) => (o as { body: Record<string, unknown> }).body;
  const change = (o: unknown, to: Partial<SentCopy>) => {
    state.copies = state.copies.map((c) => (c.id === id(o) ? { ...c, ...to } : c));
    return state.copies.find((c) => c.id === id(o));
  };
  const client = fakeClient({
    "share-hosts": () => ({ hosts }),
    "artifact-copies": () => ({ copies: state.copies }),
    version: () => ({ mode, features }),
    "share-host-can": () => can ?? { set_pages: true, tell: true, match_email: true },
    people: () => ({ sent_to: [{ id: "p1", handle: "mai", name: "Mai", server: "" }], contacts: [], blocked: [] }),
    "copy-publish": (o) => {
      const { name, ends_at, sync } = body(o) as { name?: string; ends_at?: number; sync: boolean };
      const page = {
        ...PAGE,
        id: `n${state.copies.length}`,
        created_at: 100,
        name,
        ends_at,
        sync: sync ? "auto" : "manual",
        link: "https://cz.work.test/p/new",
      };
      state.copies = [page, ...state.copies];
      return page;
    },
    "copy-set": (o) => {
      const { on, ...rest } = body(o) as { on?: boolean };
      return change(o, { ...rest, ...(on === undefined ? {} : { off: !on }) });
    },
    "copy-sync": (o) => change(o, { sync: body(o).sync ? "auto" : "manual" }),
    "copy-renew": (o) => change(o, { link: "https://cz.work.test/p/other" }),
    "copy-remove": (o) => change(o, { state: "removed" }),
    "copy-update": (o) => change(o, { version: 4, behind: 0 }),
    "copy-send": () => ({}),
    "publish-tell": (o) => ({ to: body(o).to, state: "sent" }),
    ...over,
  });
  const shell = fakeShell();
  const list = [{ id: "src1", name: "Home", url: "https://cadenza.test", addedAt: 0 }];
  const home = { ...shell, sources: { ...shell.sources, list } as Shell["sources"] };
  const onClose = jest.fn();
  await renderInApp(<ShareSheet id="t1" title="Offer for Lan" version={3} latest={3} onClose={onClose} />, { client, shell: home });
  await screen.findByRole("tab", { name: "Publish" });
  const calls = (name: string) => client.call.mock.calls.filter(([n]) => n === name).map(([, o]) => o);
  return { client, shell: home, calls, onClose };
}
const tab = (name: string) => fireEvent.press(screen.getByRole("tab", { name }));
const press = (testID: string) => fireEvent.press(screen.getByTestId(testID));

describe("Share, Send a copy", () => {
  it("has Send a copy and Publish, no Share, and says that the copy does not change", async () => {
    await open();
    expect(screen.getByRole("tab", { name: "Send a copy" }).props.accessibilityState.selected).toBe(true);
    expect(screen.queryByRole("tab", { name: "Share" })).toBeNull();
    expect(screen.getByRole("header", { name: "Offer for Lan" })).toBeTruthy();
    expect(screen.getByText("A private copy of version 3, as it is now. It does not change when you write on.")).toBeTruthy();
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
    expect(screen.queryByText("@bao")).toBeNull();
    await tab("Send a copy");
    expect(screen.getByText("@bao")).toBeTruthy();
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
  it("publishes with one press and copies the address", async () => {
    const s = await open();
    await tab("Publish");
    expect(screen.getByText("Never ends")).toBeTruthy();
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
    expect(screen.getByText("Ends in 7 days")).toBeTruthy();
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

  it("changes the page in force, and makes no other", async () => {
    const s = await open({ copies: [{ ...PAGE, behind: 1 }] });
    await tab("Publish");
    expect(screen.getByText(/You are at version 4\./)).toBeTruthy();
    await press("page-change");
    await fireEvent.press(screen.getByRole("tab", { name: "1 day" }));
    await press("page-save");
    await waitFor(() => expect(s.calls("copy-set")).toEqual([{ params: { id: "c1" }, body: { ends_at: expect.any(Number) } }]));
    expect(await screen.findByText("Ends in 24 hours")).toBeTruthy();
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
    await open({ can: { set_pages: true, tell: false, match_email: false } });
    await tab("Publish");
    await waitFor(() => expect(screen.queryByTestId("page-tell")).toBeNull());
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
    expect(screen.getByText("Ended")).toBeTruthy();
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
      expect(screen.getByTestId("share-said")).toHaveTextContent("Sent to @mai. No email went out: this server sends none"),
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
    expect(await screen.findByText(/^Sent through Work\. Someone new/)).toBeTruthy();
    expect(screen.queryByTestId("share-via")).toBeNull();
    await screen.unmount();
    await open({ hosts: [HOST, { ...HOST, id: "h2", name: "Club", url: "https://club.test" }] });
    expect(await screen.findByTestId("share-via")).toBeTruthy();
    expect(screen.queryByText(/^Sent through/)).toBeNull();
  });

  it("makes another page only with New page", async () => {
    const s = await toPages();
    await press("page-new");
    await press("page-copy");
    await waitFor(() => expect(s.calls("copy-publish")).toHaveLength(1));
    expect(await screen.findByTestId("page-switch")).toBeTruthy();
  });

  it("switches a page off and on again, at the same address", async () => {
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

  it("asks before a new address, then shows it", async () => {
    const s = await toPages();
    await press("page-c1");
    await press("page-renew");
    expect(s.calls("copy-renew")).toEqual([]);
    expect(screen.getByRole("header", { name: "New address for “Customer”?" })).toBeTruthy();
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
    expect(await screen.findByText("This host can't end or switch off a page. Unpublish works.")).toBeTruthy();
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
    expect(screen.getByTestId("page-unpublish")).toBeTruthy();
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
    expect(await screen.findByText("This host can't end or switch off a page. Unpublish works.")).toBeTruthy();
    await press("choices-done");
    expect(await screen.findByText("Never ends")).toBeTruthy();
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
