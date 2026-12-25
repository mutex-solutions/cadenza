import type { NativeScrollEvent, NativeSyntheticEvent } from "react-native";

/** Half a screen from the end counts as there, as for the list itself. */
export const NEAR_END = 0.5;

/**
 * Says where a scroll stopped, and loads more when that is near the end. The list hears its position a few times a
 * second only, so after a fast fling it can miss where it got to, and pulling on at the end tells it nothing new.
 */
export function loadAtEnd(loadMore: () => void, stoppedAt: (y: number) => void) {
  const stopped = ({ nativeEvent: e }: NativeSyntheticEvent<NativeScrollEvent>) => {
    stoppedAt(e.contentOffset.y);
    const left = e.contentSize.height - e.contentOffset.y - e.layoutMeasurement.height;
    if (left < NEAR_END * e.layoutMeasurement.height) loadMore();
  };
  return { onMomentumScrollEnd: stopped, onScrollEndDrag: stopped };
}
