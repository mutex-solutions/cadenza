import { afterEach, beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen } from "@testing-library/react-native";
import { ScrollView, StyleSheet } from "react-native";
import { fakeClient, renderInApp } from "../../test/artifact";
import { fakeKeyboard } from "../../test/keyboard";
import { CanvasScreen } from "./CanvasScreen";
import { unsavedCanvases } from "./unsavedCanvases";

jest.mock("../../native/files", () => ({ pickFiles: jest.fn(), readFiles: jest.fn() }));
jest.mock("../../native/photos", () => ({ pickPhotos: jest.fn() }));

const layout = (y: number, height: number) => ({ nativeEvent: { layout: { x: 0, y, width: 390, height } } });

/** An editor 700 tall whose text box starts at 150 and holds 1,000 of text. */
async function longText() {
  const keyboard = fakeKeyboard();
  const scrollTo = jest.spyOn(ScrollView.prototype, "scrollTo" as never).mockImplementation((() => undefined) as never);
  // React Native's own mock keeps the calls of the test before.
  scrollTo.mockClear();
  await renderInApp(<CanvasScreen />, { client: fakeClient({ access: () => ({ level: 2 }) }) });
  const body = screen.getByTestId("canvas-body");
  await fireEvent.changeText(body, "line\n".repeat(40));
  await fireEvent(screen.getByTestId("canvas-scroll"), "layout", layout(0, 700));
  await fireEvent(body, "contentSizeChange", { nativeEvent: { contentSize: { width: 300, height: 1000 } } });
  await fireEvent(body, "layout", layout(150, 1028));
  const caret = (at: number) => fireEvent(body, "selectionChange", { nativeEvent: { selection: { start: at, end: at } } });
  return { keyboard, scrollTo, body, caret };
}

const shrink = () => fireEvent(screen.getByTestId("canvas-scroll"), "layout", layout(0, 350));

describe("writing with the keyboard up", () => {
  beforeEach(() => {
    jest.useFakeTimers();
  });
  afterEach(() => {
    jest.restoreAllMocks();
    unsavedCanvases.forget();
    jest.useRealTimers();
  });

  it("ends the screen, and with it the toolbar, where the keyboard starts", async () => {
    const { keyboard } = await longText();
    const pad = () => StyleSheet.flatten(screen.getByTestId("above-keyboard").props.style).paddingBottom;
    expect(pad()).toBe(0);
    await keyboard.show(336);
    expect(pad()).toBe(336);
    await keyboard.hide();
    expect(pad()).toBe(0);
  });

  it("brings the end of a long text above the keyboard, and keeps it there while typing", async () => {
    const { scrollTo, body, caret } = await longText();
    await caret(200);
    await fireEvent(body, "focus");
    await shrink();
    // The end of the text (150 + 14 + 1000) and a line under it, at the end of the 350 left.
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 1164 + 24 - 350, animated: false });
    await fireEvent.scroll(screen.getByTestId("canvas-scroll"), { nativeEvent: { contentOffset: { y: 838 } } });
    await fireEvent(body, "contentSizeChange", { nativeEvent: { contentSize: { width: 300, height: 1026 } } });
    await fireEvent(body, "layout", layout(150, 1054));
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 838 + 26, animated: false });
  });

  it("brings the tapped line above the keyboard, and doesn't move when it is there already", async () => {
    const { scrollTo, body, caret } = await longText();
    await caret(5);
    await fireEvent(body, "pressIn", { nativeEvent: { locationY: 40 } });
    await fireEvent(body, "focus");
    await shrink();
    expect(scrollTo).not.toHaveBeenCalled();
    await fireEvent(screen.getByTestId("canvas-scroll"), "layout", layout(0, 700));
    await fireEvent(body, "pressIn", { nativeEvent: { locationY: 500 } });
    await shrink();
    expect(scrollTo).toHaveBeenLastCalledWith({ y: 150 + 500 + 24 - 350, animated: false });
  });

  it("leaves the screen alone while the text isn't being typed", async () => {
    const { scrollTo } = await longText();
    await act(async () => undefined);
    await shrink();
    expect(scrollTo).not.toHaveBeenCalled();
  });
});
