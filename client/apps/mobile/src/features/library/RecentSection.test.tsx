import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { RecentStore, type RecentEntry, type Source, type SourcesLibraryState } from "@cadenza/app-state";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { screenReaderProblems } from "../../test/a11y";
import { LibraryScreen } from "./LibraryScreen";

const NOW = Date.now();
const art: RecentEntry = {
  url: "https://home.example/a/a1",
  kind: "artifact",
  title: "Checkout",
  where: "home",
  source: "home",
  id: "a1",
  openedAt: NOW - 3_600_000,
};
const pub: RecentEntry = {
  url: "https://cadenza.mutex.solutions/p/rel",
  kind: "public",
  title: "",
  where: "cadenza.mutex.solutions",
  openedAt: NOW - 60_000,
};
const shared = libItem("sh1", {
  title: "Pricing notes",
  author: "shared",
  shared_url: "https://home.example/s/abcdefgh",
  updated_at: NOW,
  groups: { client: "shared", author: "shared" },
});

async function setup(entries: RecentEntry[], state: Partial<SourcesLibraryState> = {}, list?: Source[]) {
  const recent = new RecentStore({ shelf: { read: async () => JSON.stringify(entries), write: async () => undefined }, now: () => NOW });
  await recent.load();
  const library = fakeLibrary({
    libs: [sourceLib("home", [libItem("a1", { title: "Checkout", unread: true, updated_at: NOW }), libItem("a2"), shared])],
    ...state,
  });
  const { Wrapper, toast } = shellWith(library, list, {}, recent);
  const props = { onOpen: jest.fn(), onOpenLink: jest.fn(), onSignIn: jest.fn(), menu: { copyLink: jest.fn(), access: jest.fn() } };
  await render(<LibraryScreen {...props} />, { wrapper: Wrapper });
  return { recent, library, props, toast };
}

describe("new marks", () => {
  it("announces what is new for dotted rows without opening history", async () => {
    await setup([]);
    expect(screen.getByTestId("row-a1").props.accessibilityLabel).toMatch(/, new$/);
    expect(screen.getByTestId("row-a2").props.accessibilityLabel).not.toMatch(/new$|updated/);
    expect(screen.getByTestId("row-sh1").props.accessibilityLabel).toMatch(/, new$/);
    expect(screen.getAllByTestId("new-dot")).toHaveLength(2);
  });
  it("announces a change after opening an artifact on this phone", async () => {
    await setup([art]);
    expect(screen.getByTestId("row-a1").props.accessibilityLabel).toMatch(/, updated since you opened it$/);
  });
  it("keeps a shared copy opened from its row, with its title, so its dot goes", async () => {
    const { recent, props } = await setup([]);
    await fireEvent.press(screen.getByTestId("row-sh1"));
    expect(props.onOpenLink).toHaveBeenCalledWith("https://home.example/s/abcdefgh");
    expect(recent.getState().entries[0]).toMatchObject({ url: "https://home.example/s/abcdefgh", kind: "shared", title: "Pricing notes" });
    expect(screen.getAllByTestId("new-dot")).toHaveLength(1);
  });
});

describe("Recently viewed", () => {
  it("has no chip until something was opened", async () => {
    await setup([]);
    expect(screen.queryByTestId("chip-recent")).toBeNull();
  });
  it("does not say an artifact changed after opening if the server still marks it unread", async () => {
    // A refresh after the mark-read request failed still returns the earlier update as unread.
    const { recent } = await setup([art], {
      libs: [sourceLib("home", [libItem("a1", { title: "Checkout", unread: true, updated_at: art.openedAt - 1 })])],
    });
    await act(async () => recent.show(true));
    expect(screen.getByTestId("recent-0").props.accessibilityLabel).toMatch(/, new$/);
    expect(screen.getAllByTestId("new-dot")).toHaveLength(1);
  });
  it("shows what this phone opened, newest first, in place of the library", async () => {
    await setup([art, pub]);
    await fireEvent.press(screen.getByRole("button", { name: "Recently viewed, 2" }));
    expect(screen.getByRole("header", { name: "Recently viewed" })).toBeTruthy();
    expect(screen.getByTestId("recent-0").props.accessibilityLabel).toBe(
      "Public page on cadenza.mutex.solutions, Public page · cadenza.mutex.solutions, opened 1m ago",
    );
    expect(screen.getByTestId("recent-1").props.accessibilityLabel).toBe(
      "Checkout, Artifact · home, opened 1h ago, updated since you opened it",
    );
    expect(screen.queryByTestId("row-a2")).toBeNull();
    expect(screenReaderProblems()).toEqual([]);
  });
  it("opens an artifact in its source and a link in the browser", async () => {
    const { recent, props } = await setup([art, pub]);
    await act(async () => recent.show(true));
    await fireEvent.press(screen.getByTestId("recent-1"));
    expect(props.onOpen).toHaveBeenCalledWith("home", "a1");
    await fireEvent.press(screen.getByTestId("recent-0"));
    expect(props.onOpenLink).toHaveBeenCalledWith(pub.url);
  });
  it("removes one or all, each with Undo", async () => {
    const { recent, toast } = await setup([art, pub]);
    await act(async () => recent.show(true));
    await fireEvent.press(screen.getByRole("button", { name: "Remove Checkout from Recently viewed" }));
    expect(recent.getState().entries.map((e) => e.url)).toEqual([pub.url]);
    const [text, undo] = toast.mock.calls[0] as [string, () => void];
    expect(text).toBe("Removed from Recently viewed");
    await act(async () => undo());
    expect(recent.getState().entries).toHaveLength(2);
    await fireEvent.press(screen.getByRole("button", { name: "Clear all" }));
    expect(screen.getByText("Nothing opened yet.")).toBeTruthy();
    expect(toast).toHaveBeenLastCalledWith("Cleared Recently viewed", expect.any(Function));
  });
  it("offers Open and Remove when a row is held", async () => {
    const { recent, props } = await setup([art, pub]);
    await act(async () => recent.show(true));
    await fireEvent(screen.getByRole("button", { name: /^Checkout/ }), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Open" }));
    expect(props.onOpen).toHaveBeenCalledWith("home", "a1");
    await fireEvent(screen.getByRole("button", { name: /^Checkout/ }), "longPress");
    await fireEvent.press(screen.getByRole("menuitem", { name: "Remove, Only from Recently viewed" }));
    expect(recent.getState().entries.map((e) => e.url)).toEqual([pub.url]);
  });
  it("searches what you opened, and any other chip goes back to the library", async () => {
    const { recent, library } = await setup([art, pub]);
    await act(async () => recent.show(true));
    await fireEvent.changeText(screen.getByLabelText("Find an artifact"), "zzz");
    expect(screen.getByText("Nothing you opened matches “zzz”.")).toBeTruthy();
    await fireEvent.press(screen.getByRole("button", { name: /^Filter/ }));
    await fireEvent.press(screen.getByRole("radio", { name: "Yours" }));
    expect(library.setFilter).toHaveBeenCalled();
    expect(recent.getState().showing).toBe(false);
  });
});

it("does not cut an entry's kind and source, however large the text", async () => {
  const { recent } = await setup([{ ...art, where: "a-long-server-name.example.com" }]);
  await act(async () => recent.show(true));
  expect(screen.getByText(/ · a-long-server-name\.example\.com$/).props.numberOfLines).toBeUndefined();
});

it("lets Clear all move below the heading when the text is large", async () => {
  const { recent } = await setup([art]);
  await act(async () => recent.show(true));
  const row = screen.getByRole("button", { name: "Clear all" }).parent;
  expect(row).toBe(screen.getByRole("header", { name: "Recently viewed" }).parent);
  expect(row).toHaveStyle({ flexWrap: "wrap", paddingHorizontal: 16 });
});

it("uses the current address for a recent artifact on a moved namesake", async () => {
  const lib = (id: string, host: string) => sourceLib(id, [], { source: { id, name: "Home", host } });
  const { recent } = await setup([art], { libs: [lib("home", "now.test:9090"), lib("other", "now.test:8080")] });
  await act(async () => recent.show(true));
  expect(screen.getByTestId("recent-0").props.accessibilityLabel).toContain("Home (now.test:9090)");
  expect(screen.getByText(/Home \(now.test:9090\)/)).toBeTruthy();
});

it("keeps a namesake's address in Recently viewed while a filter shows only one of the two sources", async () => {
  const list = ["9090", "8080"].map((port, i) => ({ id: i ? "other" : "home", name: "Home", url: `https://now.test:${port}`, addedAt: i }));
  const shown = sourceLib("home", [], { source: { id: "home", name: "Home", host: "now.test:9090" } });
  const { recent } = await setup([art], { libs: [shown] }, list);
  await act(async () => recent.show(true));
  expect(screen.getByTestId("recent-0").props.accessibilityLabel).toContain("Home (now.test:9090)");
});
