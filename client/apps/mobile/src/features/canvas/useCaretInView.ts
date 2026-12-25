// Keeps the line being typed above the keyboard: the text box is as tall as its text, so only the screen around it
// scrolls. React Native doesn't say where the caret is: it is at the end of the text, or where the person tapped.
import { useRef, type ComponentRef } from "react";
import type { GestureResponderEvent, LayoutChangeEvent, NativeScrollEvent, NativeSyntheticEvent, ScrollView } from "react-native";

/** The box's own padding, above and under the text. */
const PAD = 14;
/** Kept free under the caret: its line and a little air. */
const ROOM = 24;

export function useCaretInView(atEnd: boolean) {
  const ref = useRef<ComponentRef<typeof ScrollView>>(null);
  const at = useRef({ offset: 0, height: 0, top: 0, box: 0, text: 0, tapped: 0, focused: false }).current;

  function reveal() {
    if (!at.focused || !at.height) return;
    const caret = at.top + (atEnd ? Math.min(at.box, at.text ? at.text + 2 * PAD : at.box) - PAD : at.tapped);
    const under = caret + ROOM - (at.offset + at.height);
    if (under > 0) ref.current?.scrollTo({ y: at.offset + under, animated: false });
  }

  return {
    scroller: {
      ref,
      scrollEventThrottle: 16,
      onScroll: (e: NativeSyntheticEvent<NativeScrollEvent>) => {
        at.offset = e.nativeEvent.contentOffset.y;
      },
      onLayout: (e: LayoutChangeEvent) => {
        const shorter = e.nativeEvent.layout.height < at.height;
        at.height = e.nativeEvent.layout.height;
        if (shorter) reveal();
      },
    },
    box: {
      onPressIn: (e: GestureResponderEvent) => {
        at.tapped = e.nativeEvent.locationY;
      },
      onFocus: () => {
        at.focused = true;
      },
      onBlur: () => {
        at.focused = false;
      },
      onContentSizeChange: (e: { nativeEvent: { contentSize: { height: number } } }) => {
        at.text = e.nativeEvent.contentSize.height;
      },
      onLayout: (e: LayoutChangeEvent) => {
        const { y, height } = e.nativeEvent.layout;
        const grown = at.box ? height - at.box : 0;
        Object.assign(at, { top: y, box: height });
        // What was typed is above the caret, so it moved by as much.
        if (at.focused) at.tapped += grown;
        if (grown > 0) reveal();
      },
    },
  };
}
