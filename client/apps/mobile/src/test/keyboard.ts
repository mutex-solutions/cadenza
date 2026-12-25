// Stands in for the on-screen keyboard: component tests show it at a height and hide it.
import { jest } from "@jest/globals";
import { act } from "@testing-library/react-native";
import { Keyboard, type KeyboardEvent } from "react-native";

/** Call before rendering; restore() gives the real keyboard events back. */
export function fakeKeyboard() {
  type Listener = (e: KeyboardEvent) => void;
  const on: { name: string; f: Listener }[] = [];
  const spy = jest.spyOn(Keyboard, "addListener").mockImplementation(((name: string, f: Listener) => {
    const entry = { name, f };
    on.push(entry);
    return { remove: () => void on.splice(on.indexOf(entry), 1) };
  }) as never);
  /** Tells every listener; a test's platform says it before (iOS) or after (Android) the keyboard moves. */
  const tell = (names: string[], e: KeyboardEvent) =>
    act(() => {
      const heard = on.filter((l) => names.includes(l.name));
      if (!heard.length) throw new Error(`nothing listens for ${names.join(" or ")}`);
      for (const l of heard) l.f(e);
    });
  return {
    show: (height: number) =>
      tell(["keyboardWillShow", "keyboardDidShow"], { endCoordinates: { height, screenX: 0, screenY: 0, width: 390 } } as KeyboardEvent),
    hide: () => tell(["keyboardWillHide", "keyboardDidHide"], {} as KeyboardEvent),
    restore: () => spy.mockRestore(),
  };
}
