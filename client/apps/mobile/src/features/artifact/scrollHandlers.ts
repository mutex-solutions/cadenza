import type { ScrollViewProps } from "react-native";
import type { useInView } from "./questions/useInView";
import type { usePostPages } from "./usePostPages";
import type { aroundQuestionScroll, useQuestionScroll } from "./useQuestionScroll";
import type { useScrollBack } from "./useScrollBack";

/** What the screen's scrolling tells: the place kept for Back, the pages, the question bar and the way to a question. */
export function scrollHandlers(o: {
  /** A web page fills the screen: nothing here scrolls. */
  full: boolean;
  back: ReturnType<typeof useScrollBack>;
  pages: ReturnType<typeof usePostPages>;
  inView: ReturnType<typeof useInView>;
  toQuestion: ReturnType<typeof useQuestionScroll>;
  list: ReturnType<typeof aroundQuestionScroll>["list"];
}): Pick<ScrollViewProps, "onLayout" | "onTouchStart" | "onScrollBeginDrag" | "onScroll" | "onContentSizeChange"> {
  return {
    ...o.list,
    onTouchStart: () => {
      o.list.onTouchStart();
      o.inView.onTouch();
    },
    onLayout: ({ nativeEvent: { layout } }) => {
      o.back.onLayout(layout.height);
      o.inView.onLayout(layout.height);
    },
    onScroll: ({ nativeEvent: { contentOffset } }) => {
      o.pages.onScroll(contentOffset.y);
      if (o.full) return;
      o.back.onScroll(contentOffset.y);
      o.inView.onScroll(contentOffset.y);
    },
    onContentSizeChange: (_, height) => {
      o.pages.onContentSizeChange();
      if (!o.full) o.inView.onSize(height);
      if (o.full || !o.toQuestion.onSize()) o.back.onSize(height);
    },
  };
}
