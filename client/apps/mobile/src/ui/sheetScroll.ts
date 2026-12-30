/**
 * Brings a part of a sheet into sight: a field at the end of it, with the list that opens under it, would lie behind the
 * keyboard. A part too tall for the sheet starts at its top.
 */
import { createContext, useCallback, useContext, useEffect, useRef, type ComponentRef } from "react";
import type { LayoutChangeEvent, NativeScrollEvent, NativeSyntheticEvent, ScrollView, View } from "react-native";
import { scrollFor, scrollForLine, type Place } from "./scrollFor";

type Part = Pick<ComponentRef<typeof View>, "measureLayout">;
/** Where in a part of this height the line is that has to be seen. */
export type LineIn = (height: number) => Place;

export const SheetScroll = createContext<(part: Part | null, line?: LineIn) => void>(() => undefined);

/** Call it with the part when it gets the focus and when it grows. It stays in sight when the keyboard comes after that. */
export const useSheetScroll = () => useContext(SheetScroll);

/** screen names what scrolls: another one starts at its top. */
export function useSheetScroller(screen?: string) {
  const ref = useRef<ComponentRef<typeof ScrollView>>(null);
  const content = useRef<ComponentRef<typeof View>>(null);
  const at = useRef<{ offset: number; height: number; part: Part | null; line?: LineIn }>({ offset: 0, height: 0, part: null }).current;
  useEffect(() => {
    at.offset = 0;
    at.part = null;
  }, [at, screen]);
  const show = useCallback(
    (part: Part | null, line?: LineIn) => {
      at.part = part;
      at.line = line;
      if (!part || !content.current) return;
      // Its place in the content, not in the window: that one is off while the sheet still moves.
      part.measureLayout(content.current, (_x, y, _w, height) => {
        const frame = { y: at.offset, height: at.height };
        const seen = line?.(height);
        const by = seen ? scrollForLine({ y, height }, { ...seen, y: y + seen.y }, frame) : scrollFor({ y, height }, frame);
        if (by) ref.current?.scrollTo({ y: at.offset + by, animated: true });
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
        if (shorter && at.part) show(at.part, at.line);
      },
    },
  };
}
