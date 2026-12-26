/**
 * Brings a part of a sheet into sight: a field at the end of it, with the list that opens under it, would lie behind the
 * keyboard. A part too tall for the sheet starts at its top.
 */
import { createContext, useCallback, useContext, useEffect, useRef, type ComponentRef } from "react";
import type { LayoutChangeEvent, NativeScrollEvent, NativeSyntheticEvent, ScrollView, View } from "react-native";
import { scrollFor } from "./scrollFor";

type Part = ComponentRef<typeof View>;

export const SheetScroll = createContext<(part: Part | null) => void>(() => undefined);

/** Call it with the part when it gets the focus and when it grows. It stays in sight when the keyboard comes after that. */
export const useSheetScroll = () => useContext(SheetScroll);

/** screen names what scrolls: another one starts at its top. */
export function useSheetScroller(screen?: string) {
  const ref = useRef<ComponentRef<typeof ScrollView>>(null);
  const content = useRef<Part>(null);
  const at = useRef<{ offset: number; height: number; part: Part | null }>({ offset: 0, height: 0, part: null }).current;
  useEffect(() => {
    at.offset = 0;
    at.part = null;
  }, [at, screen]);
  const show = useCallback(
    (part: Part | null) => {
      at.part = part;
      if (!part || !content.current) return;
      // Its place in the content, not in the window: that one is off while the sheet still moves.
      part.measureLayout(content.current, (_x, y, _w, height) => {
        const by = scrollFor({ y, height }, { y: at.offset, height: at.height });
        if (by > 0) ref.current?.scrollTo({ y: at.offset + by, animated: true });
      });
    },
    [at],
  );
  return {
    show,
    content,
    scroller: {
      ref,
      scrollEventThrottle: 16,
      onScroll: (e: NativeSyntheticEvent<NativeScrollEvent>) => {
        at.offset = e.nativeEvent.contentOffset.y;
      },
      onLayout: (e: LayoutChangeEvent) => {
        const { height } = e.nativeEvent.layout;
        const shorter = height < at.height;
        at.height = height;
        if (shorter && at.part) show(at.part);
      },
    },
  };
}
