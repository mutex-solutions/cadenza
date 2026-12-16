import { useMemo } from "react";
import { PanResponder, StyleSheet, View } from "react-native";

/**
 * How far a swipe from the left edge must travel to count.
 * @internal Exported for its tests.
 */
export const EDGE_SWIPE_DISTANCE = 60;

/** Width of the strip on a wide screen, past Android's system back area. */
export const EDGE_SWIPE_WIDE_WIDTH = 48;

/**
 * A strip along the left edge: a swipe from it goes back on a phone, or
 * shows the sidebar on a Fold or tablet (plan §5.3). Screen readers use
 * the Back or sidebar button instead. On a wide screen the strip reaches
 * past the system back gesture area, which takes the first ~18 dp.
 */
export function EdgeSwipe(props: { onSwipe: () => void; wide?: boolean }) {
  const pan = useMemo(
    () =>
      PanResponder.create({
        onMoveShouldSetPanResponder: (_, g) => g.dx > 10 && Math.abs(g.dy) < Math.abs(g.dx),
        onPanResponderRelease: (_, g) => {
          if (g.dx > EDGE_SWIPE_DISTANCE) props.onSwipe();
        },
      }),
    [props],
  );
  return <View style={[styles.edge, props.wide ? styles.wide : null]} {...pan.panHandlers} accessibilityElementsHidden importantForAccessibility="no-hide-descendants" />;
}

const styles = StyleSheet.create({
  edge: { position: "absolute", left: 0, top: 0, bottom: 0, width: 20 },
  wide: { width: EDGE_SWIPE_WIDE_WIDTH },
});
