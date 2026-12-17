import { useMemo } from "react";
import { PanResponder, StyleSheet, View, type PanResponderInstance } from "react-native";

/**
 * How far a swipe from the left edge must travel to count.
 * @internal Exported for its tests.
 */
export const EDGE_SWIPE_DISTANCE = 60;

/** How far from the left a wide-screen swipe may start, past Android's back area.
 * @internal Exported for its tests. */
export const EDGE_SWIPE_WIDE_WIDTH = 48;

/** Horizontal right swipe that travels far enough to count. */
function makeSwipe(onSwipe: () => void, capture?: (x0: number, dx: number, dy: number) => boolean): PanResponderInstance {
  const side = (dx: number, dy: number) => dx > 10 && Math.abs(dy) < Math.abs(dx);
  return PanResponder.create({
    onMoveShouldSetPanResponderCapture: (_, g) => capture?.(g.x0, g.dx, g.dy) ?? false,
    onMoveShouldSetPanResponder: (_, g) => !capture && side(g.dx, g.dy),
    onPanResponderRelease: (_, g) => {
      if (g.dx > EDGE_SWIPE_DISTANCE) onSwipe();
    },
  });
}

/**
 * A strip along the left edge: a swipe from it goes back on a phone, or
 * shows the sidebar on a Fold or tablet (plan §5.3). Screen readers use
 * the Back or sidebar button instead.
 */
export function EdgeSwipe(props: { onSwipe: () => void }) {
  const pan = useMemo(() => makeSwipe(props.onSwipe), [props.onSwipe]);
  return <View style={styles.edge} {...pan.panHandlers} accessibilityElementsHidden importantForAccessibility="no-hide-descendants" />;
}

/**
 * For a container on a wide screen: a swipe that starts within
 * EDGE_SWIPE_WIDE_WIDTH of the left edge shows the sidebar. It rides on the
 * container instead of an overlay, so taps on the bar's sidebar icon and the
 * content still land. Android's own back gesture owns the first ~18 dp.
 */
export function useWideSwipe(onSwipe: () => void): PanResponderInstance {
  return useMemo(
    () => makeSwipe(onSwipe, (x0, dx, dy) => x0 <= EDGE_SWIPE_WIDE_WIDTH && dx > 10 && Math.abs(dy) < Math.abs(dx)),
    [onSwipe],
  );
}

const styles = StyleSheet.create({
  edge: { position: "absolute", left: 0, top: 0, bottom: 0, width: 20 },
});
