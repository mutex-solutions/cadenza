import { useCallback, useEffect, useRef, useState } from "react";
import { BackHandler } from "react-native";
import { placeSearch, type PageEntry, type PagePlace } from "@cadenza/app-state";
import { jsCall, type BridgeMessage } from "../../lib/bridge";
import type { ReadingPlace } from "../../lib/readingPlace";
import type { GoTo } from "./useDrawnPosts";
import { usePagesScroll, type Under } from "./usePagesScroll";

/** The version on screen: its pages, if it has any, and whether it is the latest. */
interface ShownPost {
  id: string | undefined;
  pages: PageEntry[];
  latest?: boolean;
}

/** What the screen's bar over the pages shows. */
export interface PagesNav {
  /** Which page is on screen, from 0, of how many. */
  index: number;
  count: number;
  /** Contents is open. */
  contents: boolean;
  press: (what: "contents" | "next" | "previous") => void;
}

type PageAt = Extract<BridgeMessage, { type: "page" }>;

/**
 * The screen's side of a paged post. The viewer shows the pages; the screen's scroll view scrolls them, so it tells
 * the viewer where the screen's top is and scrolls when the viewer asks. Android's Back and the bar's arrow first undo
 * the steps through the pages, each to the place the reader left.
 */
export function usePostPages(under: Under, { id: postId, pages, latest = true }: ShownPost, reading: ReadingPlace = {}) {
  const paged = pages.length > 0;
  /** Runs script in the viewer; set by the view that holds it. */
  const inject = useRef<((js: string) => void) | null>(null);
  const [at, setAt] = useState<PageAt | null>(null);
  const [go, setGo] = useState<GoTo | null>(() => (postId && reading.page ? { postId, place: reading.page, how: "replace" } : null));
  const { restart, giveUp, onTop, onScrollBy, onScroll, onContentSizeChange } = usePagesScroll(under, paged, inject);
  const here = at && at.postId === postId ? at : null;
  const depth = here?.depth ?? 0;
  useEffect(() => {
    if (at) reading.page = here ? { page: here.page, ...(here.part ? { part: here.part } : {}) } : undefined;
  }, [reading, at, here]);

  const back = useCallback(() => {
    if (!postId || depth <= 0) return false;
    inject.current?.(jsCall("pageBack", postId));
    return true;
  }, [postId, depth]);

  useEffect(() => {
    if (depth <= 0) return;
    const sub = BackHandler.addEventListener("hardwareBackPress", back);
    return () => sub.remove();
  }, [depth, back]);

  // A post drawn again starts at its first step.
  const onDraw = useCallback(() => {
    setAt((a) => a && { ...a, depth: 0, contents: false });
    restart();
  }, [restart]);
  const goTo = useCallback((id: string, place: PagePlace, how: GoTo["how"]) => setGo({ postId: id, place, how }), []);

  const index = here ? pages.findIndex((p) => p.id === here.page) : -1;
  // As in the web app's address: the first page alone is the version, and the latest version needs no name.
  const place = here && (index > 0 || here.part) ? here : undefined;
  const query = paged && postId ? placeSearch({ ...(place || !latest ? { post: postId } : {}), ...(place ? { place } : {}) }) : "";
  const nav: PagesNav | null =
    index < 0 || !here || !postId
      ? null
      : {
          index,
          count: pages.length,
          contents: here.contents,
          press: (what) => inject.current?.(jsCall("pressPage", postId, what)),
        };
  return {
    /** Steps back through the pages; false when there is no step left, so Back leaves the artifact. */
    back,
    /** The bar over the pages; none until the viewer shows them. */
    nav,
    current: here?.page ?? pages[0]?.id,
    /** Opens a page of a post once it is on screen. */
    goTo,
    /** Drops the jump that waits for a longer page. */
    giveUp,
    /** What a link to the page on screen adds to the artifact's address. */
    query,
    /** For the bar: Back undoes the steps first, then leaves through `leave`. */
    bar: (leave: () => void) => ({
      onBack: () => {
        if (!back()) leave();
      },
      linkQuery: query,
      backInPages: depth > 0,
    }),
    /** For the view that holds the viewer: `inject` runs script in it, `onTop` hears where it starts. */
    viewer: { inject, onPage: setAt, onScrollBy, onDraw, go, onTop },
    onScroll,
    onContentSizeChange,
  };
}
