import { afterEach, describe, expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { Platform, StyleSheet } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { fakeKeyboard } from "../test/keyboard";
import { AboveKeyboard } from "./AboveKeyboard";
import { Text } from "./Text";

afterEach(() => {
  jest.restoreAllMocks();
});

const METRICS = { frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 0, left: 0, right: 0, bottom: 34 } };

describe("AboveKeyboard", () => {
  it.each([
    // iOS counts the bar at the bottom as part of the keyboard, Android doesn't; the app already keeps clear of it.
    ["ios", 302],
    ["android", 336],
  ] as const)("on %s ends the screen where the keyboard starts", async (os, cover) => {
    jest.replaceProperty(Platform, "OS", os);
    const keyboard = fakeKeyboard();
    await render(
      <SafeAreaProvider initialMetrics={METRICS}>
        <AboveKeyboard>
          <Text>Send</Text>
        </AboveKeyboard>
      </SafeAreaProvider>,
    );
    const pad = () => StyleSheet.flatten(screen.getByTestId("above-keyboard").props.style).paddingBottom;
    expect(pad()).toBe(0);
    await keyboard.show(336);
    expect(pad()).toBe(cover);
    await keyboard.hide();
    expect(pad()).toBe(0);
  });
});
