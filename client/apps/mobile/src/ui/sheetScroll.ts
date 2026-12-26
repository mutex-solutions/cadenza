/**
 * Brings a part of a sheet into sight: a field at the end of it, with the list that opens under it, would lie behind the
 * keyboard. A part too tall for the sheet starts at its top.
 */
import { createContext, useCallback, useContext, useRef, type ComponentRef } from "react";
import type { LayoutChangeEvent, NativeScrollEvent, NativeSyntheticEvent, ScrollView, View } from "react-native";
import { scrollFor } from "./scrollFor";

type Part = ComponentRef<typeof View>;

export const SheetScroll = createContext<(part: Part | null) => void>(() => undefined);

/** Call it with the part when it gets the focus and when it grows. It stays in sight when the keyboard comes after that. */
export const useSheetScroll = () => useContext(SheetScroll);

export function useSheetScroller() {
  const ref = useRef<ComponentRef<typeof ScrollView>>(null);
  const at = useRef<{ offset: number; height: number; part: Part | null }>({ offset: 0, height: 0, part: null }).current;
  const show = useCallback(
    (part: Part | null) => {
      at.part = part;
      part?.measureInWindow((_x, y, _w, height) =>
        ref.current?.measureInWindow((_fx, top, _fw, room) => {
          const by = scrollFor({ y, height }, { y: top, height: room });
          if (by > 0) ref.current?.scrollTo({ y: at.offset + by, animated: true });
        }),
      );
    },
    [at],
  );
  return {
    show,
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
