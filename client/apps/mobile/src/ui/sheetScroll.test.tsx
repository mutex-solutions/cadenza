import { expect, it, jest } from "@jest/globals";
import { act, renderHook } from "@testing-library/react-native";
import { useSheetScroller, type LineIn } from "./sheetScroll";

/**
 * A sheet of 400 on content where the part starts at 700 and is as tall as `height`. The sheet is still moving: each look at
 * the window finds it 24 further down.
 */
async function sheet(part: { height: number }) {
  const { result, rerender } = await renderHook((screen: string) => useSheetScroller(screen), { initialProps: "give" });
  const scrollTo = jest.fn();
  const content = {};
  const { scroller, show } = result.current;
  const now = { top: 0, offset: 0, room: 0 };
  const inWindow = (y: () => number, height: () => number) => (done: (x: number, y: number, w: number, h: number) => void) => {
    const { top } = now;
    now.top += 24;
    done(0, top + y(), 300, height());
  };
  Object.assign(scroller.ref, {
    current: {
      scrollTo,
      measureInWindow: inWindow(
        () => 0,
        () => now.room,
      ),
    },
  });
  // Without a hold on the content the sheet could only look at the window: then the places below are wrong.
  const held: { content?: object } = result.current;
  if (held.content) Object.assign(held.content, { current: content });
  const measureInWindow = inWindow(
    () => 700 - now.offset,
    () => part.height,
  );
  const measureLayout = (to: unknown, done: (x: number, y: number, w: number, h: number) => void) => {
    expect(to).toBe(content);
    done(0, 700, 300, part.height);
  };
  const room = (height: number) =>
    act(() => {
      now.room = height;
      scroller.onLayout({ nativeEvent: { layout: { x: 0, y: 0, width: 390, height } } } as never);
    });
  const scrolled = (y: number) =>
    act(() => {
      now.offset = y;
      scroller.onScroll({ nativeEvent: { contentOffset: { x: 0, y } } } as never);
    });
  await room(400);
  return {
    scrollTo,
    room,
    scrolled,
    turn: (screen: string) => rerender(screen),
    show: (line?: LineIn) => act(() => show({ measureLayout, measureInWindow } as never, line)),
  };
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

it("shows the line you write in, in a field taller than the sheet, also when the keyboard makes it shorter", async () => {
  const s = await sheet({ height: 900 });
  const last: LineIn = (height) => ({ y: height - 80, height: 80 });
  await s.show(last);
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 1200, animated: true });
  await s.scrolled(1200);
  await s.room(150);
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 1450, animated: true });
  await s.scrolled(1450);
  await s.show(() => ({ y: 0, height: 80 }));
  expect(s.scrollTo).toHaveBeenLastCalledWith({ y: 700, animated: true });
});
