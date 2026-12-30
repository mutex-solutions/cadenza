import { expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { Platform } from "react-native";
import { scrollFor, scrollForLine } from "./scrollFor";
import { SheetField } from "./SheetField";
import { textAt } from "../test/textSize";
import { SheetScroll, type LineIn } from "./sheetScroll";

it("asks the sheet to bring the field into sight when you start to write", async () => {
  const show = jest.fn();
  const onFocus = jest.fn();
  await render(
    <SheetScroll.Provider value={show}>
      <SheetField label="Your answer" testID="field" onFocus={onFocus} />
    </SheetScroll.Provider>,
  );
  expect(show).not.toHaveBeenCalled();
  await fireEvent(screen.getByTestId("field"), "focus");
  expect(show).toHaveBeenCalledTimes(1);
  expect(show).toHaveBeenCalledWith(expect.anything(), expect.any(Function));
  expect(onFocus).toHaveBeenCalledTimes(1);
});

/** A field with the text, in a sheet that keeps where the line is that it was last asked to show in a field of this height. */
async function writing(value: string, multiline = true) {
  textAt(2);
  const asked: ReturnType<LineIn>[] = [];
  const field = (text: string) => (
    <SheetScroll.Provider value={(_part, line) => void asked.push(line!(600))}>
      <SheetField label="Comment" testID="field" multiline={multiline} value={text} />
    </SheetScroll.Provider>
  );
  await render(field(value));
  const send = (name: string, nativeEvent = {}) => fireEvent(screen.getByTestId("field"), name, { nativeEvent });
  const hidden = { includeHiddenElements: true };
  return {
    asked,
    send,
    line: () => asked.at(-1),
    caret: (at: number) => send("selectionChange", { selection: { start: at, end: at } }),
    type: (text: string) => screen.rerender(field(text)),
    reach: () => screen.queryByTestId("field-reach", hidden),
    reaches: (height: number) => fireEvent(screen.getByTestId("field-reach", hidden), "layout", { nativeEvent: { layout: { height } } }),
  };
}

it("keeps the last line in sight as the field grows while you write, and leaves the sheet alone when you don't", async () => {
  const s = await writing("one");
  await s.send("contentSizeChange");
  expect(s.asked).toHaveLength(0);
  await s.send("focus");
  await s.send("contentSizeChange");
  expect(s.asked).toHaveLength(2);
  expect(s.line()).toEqual({ y: 532, height: 68 });
  // A line is as high as the text is large.
  textAt(3);
  await s.type("one two");
  await s.send("contentSizeChange");
  expect(s.line()).toEqual({ y: 498, height: 102 });
  await s.send("blur");
  await s.send("contentSizeChange");
  expect(s.asked).toHaveLength(3);
});

it("shows the line in the middle of a long text where you write, and the end again when you go there", async () => {
  const text = "The first day\nand the last";
  const s = await writing(text);
  await s.send("focus");
  await s.caret(6);
  // Up to the end of the word: it goes to the next line whole.
  expect(s.reach()).toHaveTextContent("The first\u200b");
  await s.reaches(100);
  expect(s.line()).toEqual({ y: 32, height: 68 });
  await s.caret(text.length);
  expect(s.reach()).toBeNull();
  expect(s.line()).toEqual({ y: 532, height: 68 });
});

it("tracks the edited line inside a word taller than the sheet on Android", async () => {
  const was = Platform.OS;
  Platform.OS = "android";
  try {
    const word = "a".repeat(239);
    const s = await writing(word);
    await s.send("focus");
    await s.caret(64);
    const edited = word.slice(0, 64) + "z" + word.slice(64);
    await s.type(edited);
    await s.caret(65);
    const lines = Array.from({ length: 12 }, (_, i) => ({
      text: (edited + "\u200b").slice(i * 20, i === 11 ? undefined : (i + 1) * 20),
      y: i * 44,
      height: 44,
    }));
    await s.reaches(558);
    await fireEvent(s.reach()!, "textLayout", { nativeEvent: { lines } });
    expect(s.line()).toEqual({ y: 138, height: 68 });
    // Moving within the same word does not lay it out again.
    await s.caret(125);
    expect(s.line()).toEqual({ y: 270, height: 68 });
    await s.caret(edited.length);
    expect(s.line()).toEqual({ y: 532, height: 68 });
  } finally {
    Platform.OS = was;
  }
});

it("has nothing to measure in a field of one line", async () => {
  const s = await writing("one two", false);
  await s.send("focus");
  await s.caret(1);
  expect(s.reach()).toBeNull();
});

it.each([1, 1.35, 1.94, 3.12])("follows a long answer from the last line to a middle edit and back at scale %s", async (scale) => {
  textAt(scale);
  const text = "First line\n".repeat(34) + "END";
  const part = { y: 42, height: 48 };
  const frame = { y: 0, height: 285 };
  const show = (_element: unknown, line?: LineIn) => {
    const seen = line?.(part.height);
    frame.y += seen ? scrollForLine(part, { ...seen, y: part.y + seen.y }, frame) : scrollFor(part, frame);
  };
  const answer = (value: string) => (
    <SheetScroll.Provider value={show}>
      <SheetField label="Answer" testID="field" multiline value={value} />
    </SheetScroll.Provider>
  );
  await render(answer(""));
  const field = screen.getByTestId("field");
  await fireEvent(field, "focus");
  part.height = 665 * scale;
  await screen.rerender(answer(text));
  await fireEvent(field, "contentSizeChange");
  expect(frame.y + frame.height).toBeCloseTo(part.y + part.height);
  const move = (end: number) => fireEvent(field, "selectionChange", { nativeEvent: { selection: { start: end, end } } });
  await move(110);
  await screen.rerender(answer(text.slice(0, 110) + "zz" + text.slice(110)));
  await move(112);
  const height = 209 * scale;
  await fireEvent(screen.getByTestId("field-reach", { includeHiddenElements: true }), "layout", { nativeEvent: { layout: { height } } });
  expect(frame.y).toBeLessThanOrEqual(part.y + height - 19 * scale);
  expect(frame.y + frame.height).toBeGreaterThanOrEqual(part.y + height);
  await move(text.length + 2);
  expect(frame.y + frame.height).toBeCloseTo(part.y + part.height);
  textAt(2);
});
