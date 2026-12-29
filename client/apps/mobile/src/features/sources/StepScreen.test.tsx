import { afterEach, expect, it, jest } from "@jest/globals";
import { render, screen, within } from "@testing-library/react-native";
import { Platform, StyleSheet } from "react-native";
import { SafeAreaProvider } from "react-native-safe-area-context";
import { fakeKeyboard } from "../../test/keyboard";
import { Text } from "../../ui/Text";
import { StepScreen } from "./StepScreen";

afterEach(() => {
  jest.restoreAllMocks();
});

const METRICS = { frame: { x: 0, y: 0, width: 390, height: 844 }, insets: { top: 50, left: 0, right: 0, bottom: 34 } };

// The app starts below the status bar, so a height measured from the top of the screen would end behind the keyboard.
it.each([
  ["ios", 302],
  ["android", 336],
] as const)("on %s a step ends where the keyboard starts, below a status bar too", async (os, cover) => {
  jest.replaceProperty(Platform, "OS", os);
  const keyboard = fakeKeyboard();
  await render(
    <SafeAreaProvider initialMetrics={METRICS}>
      <StepScreen title="Connect your server" onBack={() => undefined} form={<Text>Continue</Text>} />
    </SafeAreaProvider>,
  );
  await keyboard.show(336);
  const above = screen.getByTestId("above-keyboard");
  expect(within(above).getByTestId("step-form")).toBeTruthy();
  expect(StyleSheet.flatten(above.props.style).paddingBottom).toBe(cover);
});
