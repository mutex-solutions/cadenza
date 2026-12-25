// The list does not hear the last position of a fast fling: what depends on it goes by where the scroll stopped.
import { expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { fakeLibrary, libItem, shellWith, sourceLib } from "../../test/library";
import { LibraryScreen } from "./LibraryScreen";

it.each([
  ["momentumScrollEnd", 4200, 1],
  ["scrollEndDrag", 4000, 1],
  ["momentumScrollEnd", 2000, 0],
] as const)("%s at %d of 5000 loads %d more pages", async (event, y, pages) => {
  const library = fakeLibrary({ libs: [sourceLib("home", [libItem("a1")])] });
  const { Wrapper } = shellWith(library);
  const menu = { copyLink: jest.fn(), access: jest.fn() } as never;
  await render(<LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} />, { wrapper: Wrapper });
  library.loadMore.mockClear();
  await fireEvent(screen.getByTestId("library"), event, {
    nativeEvent: { contentOffset: { x: 0, y }, contentSize: { width: 400, height: 5000 }, layoutMeasurement: { width: 400, height: 800 } },
  });
  expect(library.loadMore).toHaveBeenCalledTimes(pages);
});

it.each(["momentumScrollEnd", "scrollEndDrag"])("Back returns to where a fast fling stopped, by %s", async (event) => {
  const { Wrapper } = shellWith(fakeLibrary({ libs: [sourceLib("home", [libItem("a1")])] }));
  const menu = { copyLink: jest.fn(), access: jest.fn() } as never;
  const kept = { current: 0 };
  const ui = <LibraryScreen onOpen={jest.fn()} onOpenLink={jest.fn()} onSignIn={jest.fn()} menu={menu} scroll={kept} />;
  await render(ui, { wrapper: Wrapper });
  const at = (y: number) => ({
    nativeEvent: { contentOffset: { x: 0, y }, contentSize: { width: 400, height: 5000 }, layoutMeasurement: { width: 400, height: 800 } },
  });
  await fireEvent.scroll(screen.getByTestId("library"), at(1700));
  await fireEvent(screen.getByTestId("library"), event, at(0));
  expect(kept.current).toBe(0);
});
