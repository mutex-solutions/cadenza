import { act, type screen } from "@testing-library/react-native";

type Shown = ReturnType<typeof screen.getByRole>;

const STEPS = 12;

/** Where a finger goes, in dp from where it came down. */
type Way = number | { across: number; down: number };

/**
 * A finger that comes down on `on`, `from` dp from the left edge, goes along `path` and lifts. The views
 * around it are asked from the outermost inwards, as React Native does. Says whether one of them took the finger.
 */
export async function swipe(on: Shown, from: number, ...path: Way[]): Promise<boolean> {
  const around: Shown[] = [];
  for (let at: Shown | null = on; at; at = at.parent) around.unshift(at);
  const touch = { touchActive: true, startPageX: from, startPageY: 300, startTimeStamp: 1 };
  let [x, y, time] = [from, 300, 1];
  const event = (toX = x, toY = y) => {
    const before = { previousPageX: x, previousPageY: y, previousTimeStamp: time };
    const now = { ...touch, ...before, currentPageX: toX, currentPageY: toY, currentTimeStamp: ++time };
    [x, y] = [toX, toY];
    const touchHistory = { touchBank: [now], numberActiveTouches: 1, indexOfSingleActiveTouch: 0, mostRecentTimeStamp: time };
    return { nativeEvent: { touches: [now], pageX: x, pageY: y }, touchHistory, persist: () => undefined };
  };
  const tell = (view: Shown, handler: string, e: object) => (view.props[handler] as ((e: object) => unknown) | undefined)?.(e);
  const start = event();
  let owner = around.find((view) => tell(view, "onStartShouldSetResponderCapture", start) === true);
  if (owner) return true;
  await act(async () => {
    for (const way of path) {
      const to = typeof way === "number" ? { across: way, down: 0 } : way;
      const [stepX, stepY] = [(from + to.across - x) / STEPS, (300 + to.down - y) / STEPS];
      for (let i = 1; i <= STEPS; i++) {
        const e = event(x + stepX, y + stepY);
        if (owner) tell(owner, "onResponderMove", e);
        else {
          owner = around.find((view) => tell(view, "onMoveShouldSetResponderCapture", e) === true);
          if (owner) tell(owner, "onResponderGrant", e);
        }
      }
    }
    const end = event();
    if (owner) tell(owner, "onResponderRelease", { ...end, touchHistory: { ...end.touchHistory, numberActiveTouches: 0 } });
  });
  return !!owner;
}
