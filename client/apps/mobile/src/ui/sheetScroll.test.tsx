import { expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { useSheetScroller } from "./sheetScroll";

/** A sheet of 400 on content where the part starts at 700 and is as tall as `height`. */
async function sheet(part: { height: number }) {
  const { result, rerender } = await renderHook((screen: string) => useSheetScroller(screen), { initialProps: "give" });
  const scrollTo = jest.fn();
  const content = {};
  const { scroller, show } = result.current;
  Object.assign(scroller.ref, { current: { scrollTo } });
  Object.assign(result.current.content, { current: content });
  const measureLayout = (to: unknown, done: (x: number, y: number, w: number, h: number) => void) => {
    expect(to).toBe(content);
    done(0, 700, 300, part.height);
  };
  const room = (height: number) => act(() => scroller.onLayout({ nativeEvent: { layout: { x: 0, y: 0, width: 390, height } } } as never));
  const scrolled = (y: number) => act(() => scroller.onScroll({ nativeEvent: { contentOffset: { x: 0, y } } } as never));
  await room(400);
  return { scrollTo, room, scrolled, turn: (screen: string) => rerender(screen), show: () => act(() => show({ measureLayout } as never)) };
}

it("brings the end of a part into sight, to the same place from wherever the sheet is", async () => {
  const s = await sheet({ height: 100 });
  await s.show();
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 400, animated: true });
  await s.scrolled(150);
  await s.show();
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 400, animated: true });
  await s.scrolled(400);
  await s.show();
  expect(s.scrollTo).toHaveBeenCalledTimes(2);
});

it("shows the part again when the keyboard makes the sheet shorter", async () => {
  const s = await sheet({ height: 100 });
  await s.show();
  await s.scrolled(400);
  await s.room(250);
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 550, animated: true });
});

it("forgets where it was scrolled to, and the part it showed, with another screen in the sheet", async () => {
  const s = await sheet({ height: 100 });
  await s.show();
  await s.scrolled(400);
  await s.turn("pages");
  await s.room(300);
  expect(s.scrollTo).toHaveBeenCalledTimes(1);
  await s.show();
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 500, animated: true });
});
