import { describe, expect, it, jest } from "@jest/globals";
import {
  PanResponder,
  Pressable,
  View,
  type GestureResponderEvent,
  type PanResponderCallbacks,
  type PanResponderGestureState,
} from "react-native";
import { render, screen } from "@testing-library/react-native";
import { swipe } from "../test/finger";
import { SafeArea } from "../test/safeArea";
import { withClock } from "../test/tap";
import { EDGE_SWIPE_DISTANCE, EDGE_SWIPE_WIDE_WIDTH, EdgeSwipe, SwipeBack, useWideSwipe } from "./EdgeSwipe";
import { Sheet } from "./Sheet";

const gesture = (dx: number, dy = 0) => ({ dx, dy }) as PanResponderGestureState;
const event = {} as GestureResponderEvent;
/** A move from start before the swipe is claimed: PanResponder leaves x0 at 0 until then. */
const from = (start: number, dx: number, dy = 0) => ({ x0: 0, moveX: start + dx, dx, dy }) as PanResponderGestureState;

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
  it("claims a wide-screen swipe only near the left edge, without a strip", async () => {
    const create = jest.spyOn(PanResponder, "create");
    const Probe = () => {
      useWideSwipe(() => undefined);
      return null;
    };
    await render(<Probe />);
    const config = create.mock.calls.at(-1)?.[0];
    create.mockRestore();
    if (!config) throw new Error("PanResponder.create not called");
    expect(config.onMoveShouldSetPanResponderCapture?.(event, from(30, 20))).toBe(true);
    expect(config.onMoveShouldSetPanResponderCapture?.(event, from(EDGE_SWIPE_WIDE_WIDTH + 5, 20))).toBe(false);
    expect(config.onMoveShouldSetPanResponderCapture?.(event, from(30, 20, 40))).toBe(false);
    expect(config.onMoveShouldSetPanResponderCapture?.(event, from(30, 4))).toBe(false);
    expect(config.onMoveShouldSetPanResponder?.(event, gesture(30))).toBe(false);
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

describe("SwipeBack", () => {
  it("goes back from the left edge with nothing lying over the buttons there", async () => {
    const back = jest.fn();
    const create = jest.spyOn(PanResponder, "create");
    await render(
      <SwipeBack onSwipe={back}>
        <Pressable accessibilityRole="button" />
      </SwipeBack>,
    );
    const c = create.mock.calls.at(-1)?.[0];
    create.mockRestore();
    // The strip that made half of the Heading button dead was a second child, over the screen.
    expect(screen.getByTestId("swipe-back").children).toHaveLength(1);
    expect(c?.onMoveShouldSetPanResponderCapture?.(event, from(15, 20))).toBe(true);
    expect(c?.onMoveShouldSetPanResponderCapture?.(event, from(60, 20))).toBe(false);
    expect(c?.onMoveShouldSetPanResponderCapture?.(event, from(15, 20, 40))).toBe(false);
    c?.onPanResponderRelease?.(event, gesture(EDGE_SWIPE_DISTANCE + 1));
    expect(back).toHaveBeenCalledTimes(1);
  });
  it.each([true, false])("a swipe from the edge is the sheet's own while one is open: %s", async (open) => {
    const back = jest.fn();
    await withClock(async (later) => {
      await render(
        <SwipeBack onSwipe={back}>
          <Pressable testID="button" />
          <Sheet visible={open} title="Reply" onClose={() => undefined}>
            <View testID="in-sheet" />
          </Sheet>
        </SwipeBack>,
        { wrapper: SafeArea },
      );
      later(1000); // past the moment in which a sheet takes no tap
      expect(await swipe(screen.getByTestId(open ? "in-sheet" : "button"), 15, 200)).toBe(!open);
    });
    expect(back).toHaveBeenCalledTimes(open ? 0 : 1);
  });
});
