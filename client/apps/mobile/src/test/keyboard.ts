// Stands in for the on-screen keyboard: component tests show it at a height and hide it.
import { jest } from "@jest/globals";
import { act } from "@testing-library/react-native";
import { Keyboard, type KeyboardEvent } from "react-native";

/** Call before rendering; restore() gives the real keyboard events back. */
export function fakeKeyboard() {
  const on: Record<string, (e: KeyboardEvent) => void> = {};
  const spy = jest.spyOn(Keyboard, "addListener").mockImplementation(((name: string, f: (e: KeyboardEvent) => void) => {
    on[name] = f;
    return { remove: () => undefined };
  }) as never);
  return {
    show: (height: number) =>
      act(() =>
        (on.keyboardWillShow ?? on.keyboardDidShow)!({ endCoordinates: { height, screenX: 0, screenY: 0, width: 390 } } as KeyboardEvent),
      ),
    hide: () => act(() => (on.keyboardWillHide ?? on.keyboardDidHide)!({} as KeyboardEvent)),
    restore: () => spy.mockRestore(),
  };
}
