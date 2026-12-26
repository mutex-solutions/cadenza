// Drawing rows again is the library's largest cost with many rows: only a row that changed may be drawn.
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
