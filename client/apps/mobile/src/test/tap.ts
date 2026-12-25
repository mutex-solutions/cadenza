import { jest } from "@jest/globals";
import { fireEvent } from "@testing-library/react-native";

interface Host {
  parent: Host | null;
  props: Record<string, unknown>;
}

/** A press as a finger makes it: fireEvent.press asks no view around the button whether it takes the touch for itself. */
export async function tap(button: Host): Promise<void> {
  for (let view = button.parent; view; view = view.parent) {
    const takes = view.props.onStartShouldSetResponderCapture as (() => boolean) | undefined;
    if (takes?.()) return;
  }
  await fireEvent.press(button as Parameters<typeof fireEvent.press>[0]);
}

/** Runs `test` with a clock that stands still until `later` moves it. */
export async function withClock(test: (later: (ms: number) => void) => Promise<void>): Promise<void> {
  let now = Date.now();
  const clock = jest.spyOn(Date, "now").mockImplementation(() => now);
  try {
    await test((ms) => (now += ms));
  } finally {
    clock.mockRestore();
  }
}
