// Drawing rows again is the library's largest cost with many rows: only a row that changed may be drawn.
import { renderTrace } from "../../test/renderTrace";
import { EMPTY_FILTER } from "@cadenza/app-state";
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { LibraryScreen, type LibraryScreenProps } from "./LibraryScreen";

const mockDrawn: string[] = [];
jest.mock("./Thumb", () => ({
  Thumb: (p: { item: { id: string } }) => {
    mockDrawn.push(p.item.id);
    return null;
  },
}));

const picture = (sha: string, sig: number) => `https://s.example/files/${sha.repeat(64)}?sig=${sig}`;
/** The rows as one answer of the server gives them: new objects, a new signature on each picture's link. */
const answer = (sig: number, change: Partial<LibraryItem> = {}) =>
  ["a1", "a2", "a3"].map((id) => libItem(id, { title: `Title ${id}`, thumb_url: picture("a", sig), ...(id === "a2" ? change : {}) }));
const scrolled = (y: number) => ({
  nativeEvent: { contentOffset: { x: 0, y }, contentSize: { width: 400, height: 5000 }, layoutMeasurement: { width: 400, height: 800 } },
});
const props = (): LibraryScreenProps => ({
  onOpen: jest.fn(),
  onOpenLink: jest.fn(),
  onSignIn: jest.fn(),
  menu: { copyLink: jest.fn(), access: jest.fn() },
});

async function setup() {
  const library = fakeLibrary({ libs: [sourceLib("home", answer(1))] });
  const { Wrapper } = shellWith(library);
  const { rerender } = await render(<LibraryScreen {...props()} />, { wrapper: Wrapper });
  mockDrawn.length = 0;
  return { library, rerender };
}

beforeEach(() => void (mockDrawn.length = 0));

describe("LibraryScreen drawing", () => {
  it("limits work while scrolling, searching and changing sources with 500 results", async () => {
    jest.useFakeTimers({ doNotFake: ["performance"] });
    try {
      const items = Array.from({ length: 500 }, (_, i) => libItem(`a${i}`));
      const library = fakeLibrary({ libs: [sourceLib("home", items), sourceLib("work", [])], filter: { ...EMPTY_FILTER, q: "Artifact" } });
      const { Wrapper } = shellWith(library);
      const trace = renderTrace("LibraryScreen", () => [
        ...library.refresh.mock.calls.map(() => "refresh"),
        ...library.setFilter.mock.calls.map(([f]) => f.where?.source ?? f.q),
        ...library.loadMore.mock.calls.map(() => "more"),
      ]);
      const view = await render(trace.wrap(<LibraryScreen {...props()} />), { wrapper: Wrapper });
      trace.step("500 results", 3);
      expect(mockDrawn).toHaveLength(7);
      mockDrawn.length = 0;
      for (const y of [60, 600, 1200, 1800]) await fireEvent.scroll(screen.getByTestId("library"), scrolled(y));
      trace.step("scroll library", 2);
      await act(() => screen.getByTestId("library").props.refreshControl.props.onRefresh());
      trace.step("pull", 1, ["refresh"]);
      await fireEvent.changeText(screen.getByTestId("search"), "Artifact a");
      trace.step("search key", 1);
      await act(async () => jest.advanceTimersByTimeAsync(250));
      trace.step("search pause", 1, ["Artifact a"]);
      await fireEvent.press(screen.getByRole("button", { name: /^Filter/ }));
      trace.step("filters", 1);
      await fireEvent.press(screen.getByRole("radio", { name: "work" }));
      trace.step("switch source", 2, ["work"]);
      await view.unmount();
    } finally {
      jest.useRealTimers();
    }
  });

  it("draws no row again while you scroll", async () => {
    await setup();
    for (const y of [60, 600, 1200, 1800, 0]) await fireEvent.scroll(screen.getByTestId("library"), scrolled(y));
    expect(mockDrawn).toEqual([]);
  });
  it("draws no row again when the screen around it does, and a tap still goes to the newest handler", async () => {
    const { rerender } = await setup();
    const next = props();
    await rerender(<LibraryScreen {...next} />);
    expect(mockDrawn).toEqual([]);
    await fireEvent.press(screen.getByTestId("row-a2"));
    expect(next.onOpen).toHaveBeenCalledWith("home", "a2", undefined);
  });
  it.each<[string, Partial<LibraryItem>]>([
    ["title", { title: "New title" }],
    ["picture", { thumb_url: picture("b", 2) }],
    ["need", { needs_you: true, open_questions: 1 }],
  ])("draws only the row whose %s changed when a reload gives every row anew", async (_what, change) => {
    const { library } = await setup();
    await act(() => library.emit({ libs: [sourceLib("home", answer(2))] }));
    expect(mockDrawn).toEqual([]);
    await act(() => library.emit({ libs: [sourceLib("home", answer(3, change))] }));
    expect([...new Set(mockDrawn)]).toEqual(["a2"]);
  });
});
