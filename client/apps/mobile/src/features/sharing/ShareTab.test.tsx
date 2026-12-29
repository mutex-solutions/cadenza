import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { StyleSheet } from "react-native";
import * as Clipboard from "expo-clipboard";
import { ApiError } from "@cadenza/app-transport";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";
import { held, LINK, openShare as open, PAGE, press, SENT, SHARING, tab } from "../../test/share";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));
beforeEach(() => void jest.mocked(Clipboard.setStringAsync).mockClear());

const world = { mode: "public", sharing: {} };
const full = { mode: "public", sharing: SHARING };
const type = (text: string) => fireEvent.changeText(screen.getByTestId("share-to"), text);
const DAY = 86_400_000;
const bodies = (calls: unknown[]) => calls.map((o) => (o as { body: Record<string, unknown> }).body);

describe("the tab Share", () => {
  it("is there only where the server names it, and then comes first", async () => {
    await open();
    expect(screen.queryByRole("tab", { name: "Share" })).toBeNull();
    await screen.unmount();
    await open(world);
    expect(screen.getByRole("tab", { name: "Share" }).props.accessibilityState.selected).toBe(true);
    expect(await screen.findByTestId("share-give")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("says before sending that a new person needs an account first", async () => {
    await open({ ...world, over: { version: () => ({ mode: "public", signup: "invite", features: ["several-links", "give", "share"] }) } });
    await screen.findByTestId("share-give");
    await type("@mai");
    expect(screen.queryByText(/^New people need an account here first/)).toBeNull();
    await type("lan@acme.dev");
    expect(await screen.findByText(/^New people need an account here first/)).toBeTruthy();
    await tab("Send a copy");
    await type("lan@acme.dev");
    expect(await screen.findByText(/^New people need an account here first/)).toBeTruthy();
  });

  it("says before the first share how much people will see, and which version seems to contain a key", async () => {
    const check = { state: "found", number: 2, version: 4, kind: "api-key", where: "text" };
    await open({ ...world, first: { versions: 3, files: 0, comments: 2, pages: 0, check } });
    expect(await screen.findByText(/all 3 versions and 2 comments, your answers to agents, and later changes/)).toBeTruthy();
    expect(screen.getByText(/^Version 2 seems to contain an API key, and there may be more\./)).toBeTruthy();
  });

  it("keeps the warning where it is while the first share goes out, and shows none after it", async () => {
    const s = await open(world);
    await screen.findByTestId("first-share");
    await type("@mai,");
    await press("share-give");
    await waitFor(() =>
      expect(bodies(s.calls("share-give"))).toEqual([
        { to: "@mai", role: "view", ends_at: expect.any(Number), ends_in_days: 7, as: undefined },
      ]),
    );
    expect(await screen.findByText("1 invited")).toBeTruthy();
    expect(screen.getByTestId("first-share")).toBeTruthy();
    await screen.unmount();
    const again = await open(full);
    expect(await screen.findByText("Shared with 2 · 1 invited · 1 link")).toBeTruthy();
    expect(screen.queryByTestId("first-share")).toBeNull();
    expect(again.calls("first-share")).toEqual([]);
  });

  it("puts Send and Copy link side by side, and one under the other with large text", async () => {
    const direction = async () => {
      await open(world);
      const { flexDirection } = StyleSheet.flatten((await screen.findByTestId("share-buttons")).props.style);
      await screen.unmount();
      return flexDirection;
    };
    textAt(2);
    expect(await direction()).toBeUndefined();
    textAt(1);
    expect(await direction()).toBe("row");
  });

  it("is as high while it loads as with everything in it, on every tab", async () => {
    const room = () => StyleSheet.flatten(screen.getByTestId("share-sheet-body").props.style).minHeight;
    const later = held<unknown>();
    await open({ ...world, over: { sharing: () => later.promise } });
    expect(screen.getByText("Loading…")).toBeTruthy();
    const loading = room();
    expect(loading).toBeGreaterThan(400);
    await act(async () => later.resolve({ ...SHARING, people: [], links: [] }));
    expect(await screen.findByTestId("share-give")).toBeTruthy();
    expect(room()).toBe(loading);
    await tab("Send a copy");
    expect(room()).toBe(loading);
    await tab("Share");
    await press("share-change");
    expect(room()).toBeUndefined();
  });

  it("keeps the room of the longer explanation, so that a choice doesn't move under the finger", async () => {
    textAt(2);
    await open(world);
    await fireEvent.press(await screen.findByTestId("share-change"));
    const hint = /Your public pages and sent copies stop updating/;
    // With large text that room would be a hole.
    expect(screen.queryByText(hint, { includeHiddenElements: true })).toBeNull();
    await act(async () => textAt(1));
    // The room is there; nobody sees or hears it before Can edit is chosen.
    expect(screen.getByText(hint, { includeHiddenElements: true })).toHaveStyle({ opacity: 0 });
    expect(screen.queryByText(hint)).toBeNull();
    await tab("Can edit");
    expect(screen.getByText(hint)).toBeTruthy();
  });

  it("lets you review it first: the sheet closes and the artifact opens", async () => {
    const s = await open(world);
    await fireEvent.press(await screen.findByTestId("first-share-look"));
    expect(s.onClose).toHaveBeenCalled();
    expect(s.shell.nav).toHaveBeenCalledWith({ type: "open", source: "src1", id: "t1" });
  });

  it("gives with what is chosen under Change", async () => {
    const s = await open(world);
    await fireEvent.press(await screen.findByTestId("share-change"));
    await tab("Can edit");
    expect(screen.getByText(/Your public pages and sent copies stop updating/)).toBeTruthy();
    expect(screen.getByRole("header", { name: "Access" })).toBeTruthy();
    await tab("30 days");
    expect(screenReaderProblems()).toEqual([]);
    await press("share-choices-done");
    expect(screen.getByText("Can edit")).toBeTruthy();
    expect(screen.getByText("expires in 30 days · anyone with the link")).toBeTruthy();
    await type("@mai, thu@example.com,");
    await press("share-give");
    await waitFor(() =>
      expect(bodies(s.calls("share-give")).map((b) => [b.to, b.role])).toEqual([
        ["@mai", "edit"],
        ["thu@example.com", "edit"],
      ]),
    );
  });

  it("sends to nobody while two are in the field of one", async () => {
    const s = await open(world);
    await fireEvent.press(await screen.findByTestId("share-change"));
    await press("share-one-person");
    await press("share-choices-done");
    await type("@mai, @bao,");
    expect(screen.getByTestId("share-too-many")).toBeTruthy();
    await press("share-give");
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    expect(s.calls("share-give")).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Remove @bao" }));
    await press("share-give");
    await waitFor(() => expect(s.calls("share-give")).toHaveLength(1));
  });

  it("keeps the personal link on Share and says which link was copied", async () => {
    const first = held<unknown>();
    await open({ ...world, over: { "share-link-create": () => first.promise } });
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    await tab("Send a copy");
    expect(screen.queryByTestId("share-copy-private")).toBeNull();
    await tab("Share");
    await press("share-copy-private");
    expect(await screen.findByText("Personal link copied")).toBeTruthy();
    await tab("Publish");
    expect(screen.queryByText("Personal link copied")).toBeNull();
    expect(Clipboard.setStringAsync).toHaveBeenCalledTimes(1);
    await act(async () => first.resolve({ ...LINK, address: "https://cadenza.test/l/older" }));
    expect(Clipboard.setStringAsync).toHaveBeenCalledTimes(1);
  });

  it("keeps the newer copied link when a closed sheet gets its answer late", async () => {
    const first = held<unknown>();
    const old = await open({ ...world, over: { "share-link-create": () => first.promise } });
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    expect(old.calls("share-link-create")).toHaveLength(1);
    await screen.unmount();

    await open(world);
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/made");
    await act(async () => first.resolve({ ...LINK, address: "https://cadenza.test/l/older" }));
    expect(Clipboard.setStringAsync).toHaveBeenLastCalledWith("https://cadenza.test/l/made");
  });

  describe("only for one person", () => {
    const one = async (w: Parameters<typeof open>[0] = world) => {
      const s = await open(w);
      await fireEvent.press(await screen.findByTestId("share-change"));
      await press("share-one-person");
      await press("share-choices-done");
      return s;
    };

    it("lets in one after Send, until somebody else is chosen under Change", async () => {
      const s = await one();
      await type("mai@example.com,");
      await press("share-give");
      await screen.findByText(/invite someone else/);
      expect(screen.queryByText("Sent to mai@example.com")).toBeNull();
      expect(screen.getByText("Invited mai@example.com. Press Change to invite someone else.")).toBeTruthy();
      await type("@bao,");
      await press("share-give");
      await fireEvent(screen.getByTestId("share-to"), "submitEditing");
      await press("share-copy-link");
      await tab("Publish");
      await tab("Share");
      await press("share-give");
      expect(s.calls("share-give")).toHaveLength(1);
      expect(s.calls("share-link-create")).toEqual([]);
      await press("share-change");
      await press("share-choices-done");
      await press("share-give");
      await waitFor(() => expect(s.calls("share-give")).toHaveLength(2));
    });

    it("sends to nobody after Copy link, and copies that same link again", async () => {
      const s = await one();
      await press("share-copy-link");
      await screen.findByText(/^This link is for one person/);
      await type("@mai,");
      await press("share-give");
      expect(s.calls("share-give")).toEqual([]);
      await press("share-copy-link");
      await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledTimes(2));
      expect(s.calls("share-link-create")).toHaveLength(1);
    });

    it("sends to nobody while the link is being made, also from another tab and back", async () => {
      const answer = held<unknown>();
      const s = await one({ ...world, over: { "share-link-create": () => answer.promise } });
      await type("@mai,");
      await press("share-copy-link");
      await tab("Publish");
      await tab("Share");
      await press("share-give");
      await press("share-change");
      expect(screen.queryByTestId("share-one-person")).toBeNull();
      await act(async () => answer.resolve({ ...LINK, id: "sl7", one_person: true, address: "https://cadenza.test/l/late" }));
      await press("share-give");
      expect(s.calls("share-give")).toEqual([]);
    });

    it("sends to nobody once the answer to Copy link was lost", async () => {
      const lost = () => {
        throw new ApiError("offline", "No connection", 0);
      };
      const s = await one({ ...world, over: { "share-link-create": lost } });
      await press("share-copy-link");
      await screen.findByTestId("share-give-error");
      await type("@mai,");
      await press("share-give");
      expect(s.calls("share-give")).toEqual([]);
    });
  });

  it("lets nothing out before the look for passwords has answered", async () => {
    const look = held<unknown>();
    const s = await open({ ...world, over: { "first-share": () => look.promise } });
    await screen.findByText("Checking for passwords and keys…");
    await type("@mai,");
    await press("share-give");
    await fireEvent(screen.getByTestId("share-to"), "submitEditing");
    await press("share-copy-link");
    expect([s.calls("share-give"), s.calls("share-link-create")]).toEqual([[], []]);
    await act(async () => look.resolve({ versions: 1, files: 0, comments: 0, pages: 0, check: { state: "unfinished" } }));
    await press("share-give");
    await waitFor(() => expect(s.calls("share-give")).toHaveLength(1));
  });

  it("leads to who can see it also when only a copy or a page is out", async () => {
    for (const [copy, count, row] of [
      [SENT, "1 copy sent", "who-copies"],
      [PAGE, "1 public page", "who-pages"],
    ] as const) {
      await open({ ...world, copies: [copy] });
      await fireEvent.press(await screen.findByTestId("share-who-row"));
      expect(screen.getByTestId(row)).toBeTruthy();
      await press("sheet-back");
      expect(screen.getByText(count)).toBeTruthy();
      await screen.unmount();
    }
  });

  it("makes a new link when the one there has less than half its time left", async () => {
    const old = { ...LINK, name: undefined, created_at: Date.now() - 7 * DAY + 600_000, ends_at: Date.now() + 600_000 };
    const s = await open({ mode: "public", sharing: { ...SHARING, links: [old] } });
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalled());
    expect(s.calls("share-link-create")).toHaveLength(1);
  });

  it("makes one link, and copies that one the next time", async () => {
    const s = await open(world);
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/made"));
    expect(await screen.findByText("1 link")).toBeTruthy();
    await press("share-copy-link");
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledTimes(2));
    expect(s.calls("share-link-create")).toHaveLength(1);
    expect(s.calls("share-link-address")).toHaveLength(1);
  });

  it("says why a link could not be made", async () => {
    const refused = () => {
      throw new ApiError("invalid", "this artifact has 20 links, the most allowed", 422);
    };
    await open({ ...world, over: { "share-link-create": refused } });
    await fireEvent.press(await screen.findByTestId("share-copy-link"));
    expect(await screen.findByTestId("share-give-error")).toBeTruthy();
    expect(Clipboard.setStringAsync).not.toHaveBeenCalled();
  });

  it("offers nothing that can't work on a server only you can open, and starts on Send a copy there", async () => {
    await open({ mode: "local", sharing: {} });
    expect(screen.getByRole("tab", { name: "Send a copy" }).props.accessibilityState.selected).toBe(true);
    await tab("Share");
    expect(await screen.findByText(/^Home is private/)).toBeTruthy();
    expect(screen.queryByTestId("share-give")).toBeNull();
  });

  it("on a home server with nowhere to send says so before anybody is typed, with what to do", async () => {
    await open({ mode: "local", sharing: {}, hosts: [] });
    expect(await screen.findByText(/^Home is for one person: you\. To share with others, connect a server they can reach/)).toBeTruthy();
    expect(screen.getByText(/under Server admin in the web app\.$/)).toBeTruthy();
    expect(screen.queryByTestId("share-to")).toBeNull();
    expect(screen.getByRole("button", { name: "Connect Cadenza Hosted" })).toBeTruthy();
    await tab("Share");
    expect(await screen.findByTestId("share-alone")).toBeTruthy();
    expect(screen.queryByTestId("share-give")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("offers nothing for an artifact an admin closed", async () => {
    await open({ mode: "public", sharing: { ...SHARING, taken_down: true } });
    expect(await screen.findByText(/^An admin took this down after a report/)).toBeTruthy();
    expect(screen.queryByTestId("share-give")).toBeNull();
    expect(screen.getByTestId("share-who-row")).toBeTruthy();
  });

  it("says why who can see it can't be read", async () => {
    const lost = () => {
      throw new ApiError("offline", "No connection", 0);
    };
    let offline = true;
    await open({ ...world, over: { sharing: () => (offline ? lost() : SHARING) } });
    expect(await screen.findByTestId("share-load-error")).toBeTruthy();
    expect(screen.queryByTestId("share-give")).toBeNull();
    offline = false;
    await fireEvent.press(screen.getByText("Try again"));
    expect(await screen.findByTestId("share-give")).toBeTruthy();
    expect(screen.queryByTestId("share-load-error")).toBeNull();
  });
});
