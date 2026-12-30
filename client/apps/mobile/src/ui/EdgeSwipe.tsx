import { useMemo, type ReactNode } from "react";
import { PanResponder, StyleSheet, View, type PanResponderInstance } from "react-native";
import { sheetsOpen } from "./sheetsOpen";

/**
 * How far a swipe from the left edge must travel to count.
 * @internal Exported for its tests.
 */
export const EDGE_SWIPE_DISTANCE = 60;

/** How far from the left a wide-screen swipe may start, past Android's back area. */
export const EDGE_SWIPE_WIDE_WIDTH = 48;

/** Width of the edge a phone's swipe back starts from. */
const EDGE_WIDTH = 20;

/** Horizontal right swipe that travels far enough to count; within: its container claims it when it starts this near the left edge. */
function makeSwipe(onSwipe: () => void, within?: number): PanResponderInstance {
  const side = (dx: number, dy: number) => dx > 10 && Math.abs(dy) < Math.abs(dx);
  return PanResponder.create({
    // Where it started is moveX - dx: x0 is still 0 until the swipe is claimed. React also tells a screen of touches in
    // a sheet drawn inside it: those are the sheet's own.
    onMoveShouldSetPanResponderCapture: (_, g) => within !== undefined && g.moveX - g.dx <= within && side(g.dx, g.dy) && !sheetsOpen.any(),
    onMoveShouldSetPanResponder: (_, g) => within === undefined && side(g.dx, g.dy),
    onPanResponderRelease: (_, g) => {
      if (g.dx > EDGE_SWIPE_DISTANCE) onSwipe();
    },
  });
}

/**
 * A strip along the left edge: a swipe from it goes back on a phone, or shows
 * the sidebar on a Fold or tablet. Screen readers use the Back or sidebar
 * button instead.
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
  return useMemo(() => makeSwipe(onSwipe, EDGE_SWIPE_WIDE_WIDTH), [onSwipe]);
}

/** A screen with buttons at its left edge: a swipe from there goes back, and taps there land, as no strip lies over them. */
export function SwipeBack(props: { onSwipe: () => void; children: ReactNode }) {
  const { onSwipe } = props;
  const pan = useMemo(() => makeSwipe(onSwipe, EDGE_WIDTH), [onSwipe]);
  return (
    <View testID="swipe-back" style={styles.fill} {...pan.panHandlers}>
      {props.children}
    </View>
  );
}

const styles = StyleSheet.create({
  fill: { flex: 1 },
  edge: { position: "absolute", left: 0, top: 0, bottom: 0, width: EDGE_WIDTH },
});
