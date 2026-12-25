// A screen reader that is on, and what the app does for it.
import { jest } from "@jest/globals";
import { AccessibilityInfo, type HostInstance } from "react-native";
import { act } from "@testing-library/react-native";

/** Turns a screen reader on for one test. `focused` lists the texts, or names of fields, it was moved to; end with `off`. */
export function screenReaderOn() {
  const enabled = jest.spyOn(AccessibilityInfo, "isScreenReaderEnabled").mockResolvedValue(true);
  const event = jest.spyOn(AccessibilityInfo, "sendAccessibilityEvent").mockClear();
  return {
    focused: async (): Promise<unknown[]> => {
      await act(async () => undefined);
      return event.mock.calls
        .filter((c) => c[1] === "focus")
        .map(([view]) => (view as HostInstance & { props: Record<string, unknown> }).props)
        .map((p) => p.children ?? p.accessibilityLabel);
    },
    off: () => {
      enabled.mockResolvedValue(false);
      event.mockClear();
    },
  };
}
