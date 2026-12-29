// Where things go from Share, whatever the order of choosing a server, losing it, looking at another tab and coming back.
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { ShareHost } from "@cadenza/app-transport/api";
import { HOST, openShare, press, tab } from "../../test/share";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
const mockStore = new Map<string, string>();
jest.mock("../../native/secureStore", () => ({
  secureStore: {
    getItemAsync: jest.fn(async (k: string) => mockStore.get(k) ?? null),
    setItemAsync: jest.fn(async (k: string, v: string) => void mockStore.set(k, v)),
  },
}));
beforeEach(() => mockStore.clear());

const GONE = "The server you chose is not connected any more. Choose another one.";
const CLUB = { ...HOST, id: "h2", name: "Club", url: "https://club.test" };
/** Connected again: another server, or another account, at the address Club had. */
const AGAIN = { ...CLUB, id: "h3" };

/** Share on a Public server that is connected to Work and Club. */
async function open() {
  const s = await openShare({ hosts: [HOST, CLUB], mode: "public", sharing: {} });
  return {
    connected: async (...hosts: ShareHost[]) => {
      s.state.hosts = hosts;
      await s.changed();
    },
    /** What left this phone, and for which server. */
    left: () =>
      ["copy-publish", "copy-send", "share-give", "share-link-create"].flatMap((name) =>
        s.calls(name).map((o) => [name, (o as { body: { host_id?: string } }).body.host_id]),
      ),
  };
}
type World = Awaited<ReturnType<typeof open>>;

const type = (testID: string, text: string) => fireEvent.changeText(screen.getByTestId(testID), text);

const PANES = {
  Publish: {
    tab: "Publish",
    choose: async () => {
      await press("page-change");
      await fireEvent.press(screen.getByRole("radio", { name: "Club, club.test" }));
      await press("choices-done");
    },
    other: () => fireEvent.press(screen.getByRole("radio", { name: "Work, cz.work.test" })),
    go: () => press("page-copy"),
    blocked: async () => {
      expect(screen.queryByTestId("page-copy")).toBeNull();
      expect(screen.queryByTestId("page-tell")).toBeNull();
    },
    call: "copy-publish",
  },
  Send: {
    tab: "Send a copy",
    choose: () => fireEvent.press(screen.getByRole("tab", { name: "Club" })),
    other: () => fireEvent.press(screen.getByRole("tab", { name: "Work" })),
    go: async () => {
      await type("share-to", "mai@example.com");
      await waitFor(() => expect(screen.getByTestId("share-send").props.accessibilityState.disabled).toBe(false));
      await press("share-send");
    },
    blocked: async () => {
      await type("share-to", "mai@example.com");
      expect(screen.getByTestId("share-send").props.accessibilityState.disabled).toBe(true);
      await fireEvent(screen.getByTestId("share-to"), "submitEditing");
      await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    },
    call: "copy-send",
  },
};

const ORDERS: Record<string, (s: World, look: () => Promise<void>, back: () => Promise<void>) => Promise<void>> = {
  "it goes, then a look at another tab": async (s, look, back) => {
    await s.connected(HOST);
    await look();
    await back();
  },
  "it goes during a look at another tab": async (s, look, back) => {
    await look();
    await s.connected(HOST);
    await back();
  },
  "it goes after a look at another tab": async (s, look, back) => {
    await look();
    await back();
    await s.connected(HOST);
  },
  "it disconnects this server": async (s, look, back) => {
    await s.connected(HOST, { ...CLUB, disconnected: true });
    await look();
    await back();
  },
  "another one comes under its address during the look": async (s, look, back) => {
    await look();
    await s.connected(HOST, AGAIN);
    await back();
  },
  "another one comes under its address after the look": async (s, look, back) => {
    await s.connected(HOST);
    await look();
    await back();
    await s.connected(HOST, AGAIN);
  },
};

describe.each(Object.entries(PANES))("%s, with a server chosen", (_, pane) => {
  const others = ["Share", "Send a copy", "Publish"].filter((t) => t !== pane.tab);

  it.each(others)("goes there after a look at %s", async (other) => {
    const s = await open();
    await tab(pane.tab);
    await pane.choose();
    await tab(other);
    await tab(pane.tab);
    await pane.go();
    await waitFor(() => expect(s.left()).toEqual([[pane.call, "h2"]]));
  });

  it.each(others.flatMap((other) => Object.keys(ORDERS).map((order) => [order, other] as const)))(
    "asks and sends nothing when %s (%s)",
    async (order, other) => {
      const s = await open();
      await tab(pane.tab);
      await pane.choose();
      await ORDERS[order]!(
        s,
        async () => void (await tab(other)),
        async () => void (await tab(pane.tab)),
      );
      expect(screen.getByText(GONE)).toBeTruthy();
      await pane.blocked();
      expect(s.left()).toEqual([]);
      // What the person chooses then is where it goes.
      await pane.other();
      expect(screen.queryByText(GONE)).toBeNull();
      await pane.go();
      await waitFor(() => expect(s.left()).toEqual([[pane.call, "h1"]]));
    },
  );
});

describe("Publish", () => {
  it("has an @name looked at again when another server comes under the same address", async () => {
    const s = await open();
    await tab("Publish");
    await PANES.Publish.choose();
    await screen.findByTestId("page-tell");
    await type("share-to", "@mai,");
    await s.connected(HOST, AGAIN);
    await fireEvent.press(screen.getByRole("radio", { name: "Club, club.test" }));
    expect(await screen.findByRole("button", { name: "@mai, On Club this could be someone else. Press to check." })).toBeTruthy();
    expect(s.left()).toEqual([]);
  });
});

describe.each([
  ["share-give", "share-give"],
  ["share-copy-link", "share-link-create"],
])("Share: %s", (button, call) => {
  it.each(Object.keys(ORDERS))("uses this server when %s", async (order) => {
    const s = await open();
    await tab("Send a copy");
    await PANES.Send.choose();
    await tab("Publish");
    await PANES.Publish.choose();
    await tab("Share");
    await ORDERS[order]!(
      s,
      async () => void (await tab("Publish")),
      async () => void (await tab("Share")),
    );
    expect(screen.queryByText(GONE)).toBeNull();
    if (button === "share-give") await type("share-to", "@mai");
    await waitFor(() => expect(screen.getByTestId(button).props.accessibilityState.disabled).toBe(false));
    await press(button);
    await waitFor(() => expect(s.left()).toEqual([[call, undefined]]));
  });
});
