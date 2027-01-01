/** Has the host page draw the posts and their pins, again only when that is needed. */
import { useEffect, useRef, type RefObject } from "react";
import type { PagePlace } from "@cadenza/app-state";
import { jsCall, type HostMarker, type HostPost } from "../../lib/bridge";

/** A page to open on a post, once; another request is another object. */
export interface GoTo {
  postId: string;
  place: PagePlace;
  /** push: a step Back returns from. */
  how: "push" | "replace";
}

interface Drawn {
  posts: HostPost[];
  markers: Record<string, HostMarker[]>;
  full: boolean;
  go?: GoTo | null;
  onDraw?: () => void;
  comments?: boolean;
  commenting?: boolean;
}

export function useDrawnPosts(
  web: RefObject<{ injectJavaScript: (js: string) => void } | null>,
  page: { ready: boolean; loads: number },
  p: Drawn,
) {
  const { ready, loads } = page;
  // Drawing again reloads web pages and starts a paged post over, so what arrives in full screen waits, a new reply only
  // changes the pins, and a post is drawn again only when it changed or one of its files didn't load.
  const drawn = useRef<(Pick<Drawn, "posts" | "markers"> & { json: string; comments: boolean }) | null>(null);
  /** The files that didn't load and haven't come since. */
  const filesMissing = useRef(new Set<string>());
  /** The page each post was on last, to draw it there again. */
  const pageOf = useRef<Record<string, PagePlace>>({});
  const went = useRef<GoTo | null>(null);
  const { posts, markers, full, go, onDraw, comments = false, commenting = false } = p;
  useEffect(() => {
    if (!ready) return;
    const run = (js: string) => web.current?.injectJavaScript(js);
    const last = drawn.current;
    const pins = (before: Drawn["markers"]) => {
      for (const postId of new Set([...Object.keys(before), ...Object.keys(markers)])) {
        const was = before[postId];
        const next = markers[postId];
        if (was !== next && (!was || !next || JSON.stringify(was) !== JSON.stringify(next))) run(jsCall("markers", postId, next ?? []));
      }
    };
    if (full) {
      // Pins move nothing: one that was just written shows on the opened picture.
      if (last && last.markers !== markers) {
        pins(last.markers);
        drawn.current = { ...last, markers };
      }
      return;
    }
    const json = last?.posts === posts ? last.json : JSON.stringify(posts);
    const redraw = !last || last.json !== json || last.comments !== comments || (last.posts !== posts && filesMissing.current.size > 0);
    const to = go && go !== went.current && posts.some((p) => p.id === go.postId) ? go : null;
    if (to) {
      went.current = to;
      // The viewer may not have loaded yet. Keep the request until it tells us which page it opened.
      pageOf.current[to.postId] = to.place;
    }
    if (redraw) {
      filesMissing.current.clear();
      const at = posts.flatMap((p) => {
        const place = pageOf.current[p.id];
        return place ? [[p.id, place] as const] : [];
      });
      const more = comments ? [Object.fromEntries(at), true] : at.length ? [Object.fromEntries(at)] : [];
      run(jsCall("render", posts, ...more));
      onDraw?.();
    } else if (to) run(jsCall("openPage", to.postId, to.place, to.how));
    if (redraw) pins({});
    else if (last.markers !== markers) pins(last.markers);
    drawn.current = { posts, markers, json, comments };
  }, [web, ready, loads, full, posts, markers, go, onDraw, comments]);

  const wasCommenting = useRef(false);
  useEffect(() => {
    if (wasCommenting.current && !commenting) web.current?.injectJavaScript(jsCall("commented"));
    wasCommenting.current = !!commenting;
  }, [web, commenting]);

  return { drawn, filesMissing, pageOf };
}
