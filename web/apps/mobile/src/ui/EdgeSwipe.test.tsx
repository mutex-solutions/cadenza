import { describe, expect, it, jest } from "@jest/globals";
import { PanResponder, type GestureResponderEvent, type PanResponderCallbacks, type PanResponderGestureState } from "react-native";
import { render, screen } from "@testing-library/react-native";
import { EDGE_SWIPE_DISTANCE, EDGE_SWIPE_WIDE_WIDTH, EdgeSwipe } from "./EdgeSwipe";

const gesture = (dx: number, dy = 0) => ({ dx, dy }) as PanResponderGestureState;
const event = {} as GestureResponderEvent;

/** Renders EdgeSwipe and returns the callbacks it gave PanResponder. */
async function renderEdge(onSwipe: () => void): Promise<PanResponderCallbacks> {
  const create = jest.spyOn(PanResponder, "create");
  await render(<EdgeSwipe onSwipe={onSwipe} />);
  const config = create.mock.calls.at(-1)?.[0];
  create.mockRestore();
  if (!config) throw new Error("PanResponder.create not called");
  return config;
}

describe("EdgeSwipe", () => {
  it("reaches past the system back area on a wide screen", async () => {
    await render(<EdgeSwipe wide onSwipe={() => undefined} />);
    const style = (screen.toJSON() as unknown as { props: { style: object[] } }).props.style;
    expect(style).toContainEqual({ width: EDGE_SWIPE_WIDE_WIDTH });
    expect(EDGE_SWIPE_WIDE_WIDTH).toBeGreaterThan(20);
  });
  it("is hidden from screen readers", async () => {
    await renderEdge(() => undefined);
    const strip = screen.toJSON() as { props: Record<string, unknown> };
    expect(strip.props.accessibilityElementsHidden).toBe(true);
    expect(strip.props.importantForAccessibility).toBe("no-hide-descendants");
  });
  it("claims horizontal moves only", async () => {
    const c = await renderEdge(() => undefined);
    expect(c.onMoveShouldSetPanResponder?.(event, gesture(30, 5))).toBe(true);
    expect(c.onMoveShouldSetPanResponder?.(event, gesture(30, 40))).toBe(false);
    expect(c.onMoveShouldSetPanResponder?.(event, gesture(5, 0))).toBe(false);
    expect(c.onMoveShouldSetPanResponder?.(event, gesture(-30, 0))).toBe(false);
  });
  it("calls onSwipe only when the swipe travels far enough", async () => {
    const onSwipe = jest.fn();
    const c = await renderEdge(onSwipe);
    c.onPanResponderRelease?.(event, gesture(EDGE_SWIPE_DISTANCE));
    expect(onSwipe).not.toHaveBeenCalled();
    c.onPanResponderRelease?.(event, gesture(EDGE_SWIPE_DISTANCE + 1));
    expect(onSwipe).toHaveBeenCalledTimes(1);
  });
});
