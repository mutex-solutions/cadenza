import { useEffect, useRef } from "react";
import { pinnedReplies, postPages } from "@cadenza/app-state";
import type { PostView, ReplyView, Spot } from "@cadenza/app-transport/api";
import { backCloses, glide, loadThrough, pagesInAddress, renderPost, type Marker, type PostViewer } from "@cadenza/viewer";
import { useServices } from "../../../app/services.tsx";
import { untilLoaded } from "../../../app/staleChunks.ts";
import { Html } from "./Html.tsx";
import { inlineNames, placeInlineFiles } from "./inlineFiles.ts";
import { barBottom, watchBars } from "./pagesHost.ts";
import type { Pictures } from "../usePictures.tsx";
import { ReplyItem } from "./ReplyItem.tsx";

loadThrough(untilLoaded);

/**
 * Numbers the pins on a post 1, 2, 3… in the order they were sent.
 * @internal Exported for its tests.
 */
export function markersFor(replies: ReplyView[]): Marker[] {
  return pinnedReplies(replies).map((r, i) => ({ id: r.id, spot: r.spot, label: String(i + 1) }));
}

/** One post: its title, summary and attachments (drawn by the shared viewer), then the replies on it. */
export function PostCard({
  post,
  replies,
  latest = true,
  onViewer,
  threadTitle,
  pictures,
}: {
  post: PostView;
  /** Whether it is the newest version, the one an address without a version is about. */
  latest?: boolean;
  /** The artifact's title above: a post with the same title doesn't repeat it. */
  threadTitle?: string;
  replies: ReplyView[];
  onViewer: (postId: string, v: PostViewer | null) => void;
  /** Hears of an opened picture, and writes the comments on one. */
  pictures: Pictures;
}) {
  const { resolveFile } = useServices();
  const box = useRef<HTMLDivElement>(null);
  const summary = useRef<HTMLDivElement>(null);
  const inline = inlineNames(post.summary_html ?? "");
  const shown = post.attachments.filter((a) => !(a.file && (inline.has(a.file.name) || inline.has(`cadenza-file:${a.file.sha256}`))));
  const viewer = useRef<PostViewer | null>(null);
  const isLatest = useRef(latest);
  useEffect(() => {
    isLatest.current = latest;
  }, [latest]);
  const host = useRef(pictures);
  useEffect(() => {
    host.current = pictures;
  }, [pictures]);
  const markers = markersFor(replies);
  const markerKey = markers.map((m) => m.id).join(",");

  useEffect(() => {
    const el = box.current;
    if (!el) return;
    const first = postPages(post)[0]?.id;
    const pages = first
      ? pagesInAddress({
          post: post.id,
          latest: () => isLatest.current,
          first,
          viewer: () => viewer.current,
          head: barBottom,
          onHead: watchBars,
        })
      : undefined;
    const v = renderPost(el, shown, {
      resolveFile,
      pageFrame: "/page-frame.html",
      followsLook: true,
      onMarkerClick: (id) => document.getElementById(`reply-${id}`)?.scrollIntoView({ behavior: glide(), block: "center" }),
      ...(pages ? { pages: pages.host } : {}),
      media: {
        back: (close) => backCloses(close),
        onOpen: (on) => host.current.onOpen(on),
        ...(pictures.comment ? { comment: async (spot) => host.current.comment?.(post.id, spot) } : {}),
      },
    });
    viewer.current = v;
    onViewer(post.id, v);
    return () => {
      onViewer(post.id, null);
      viewer.current = null;
      pages?.stop();
      v.destroy();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- posts are final: the attachments never change for an id
  }, [post.id]);

  useEffect(() => {
    const el = summary.current;
    const files = post.attachments.flatMap((a) => (a.file ? [a.file] : []));
    const attachmentOf = (sha: string) => post.attachments.find((a) => a.file?.sha256 === sha)?.index;
    if (el && inline.size)
      void placeInlineFiles(el, files, resolveFile, (all, at, without) =>
        viewer.current?.openFiles(
          all.map((p) => ({ ...p, attachment: attachmentOf(p.file.sha256) })),
          at,
          without,
        ),
      );
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per post: the html and files don't change
  }, [post.id]);

  useEffect(() => {
    viewer.current?.setMarkers(markers);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- markerKey stands for markers, which is a new array each render
  }, [markerKey, post.id]);

  const labels = new Map(markers.map((m) => [m.id, m.label]));
  return (
    <article className="post" id={`post-${post.id}`} aria-labelledby={`post-title-${post.id}`}>
      <div className={post.title.trim() === threadTitle?.trim() ? "post-head sr-only" : "post-head"}>
        <h2 id={`post-title-${post.id}`}>{post.title}</h2>
      </div>
      {post.summary_html && (
        <div ref={summary}>
          <Html className="post-summary" html={post.summary_html} tableName={post.title} />
        </div>
      )}
      <div className="post-body" ref={box} />
      {replies.length > 0 && (
        <div className="post-replies" aria-label="Your replies on this post">
          {replies.map((r) => (
            <ReplyItem
              key={r.id}
              reply={r}
              post={post}
              marker={labels.get(r.id)}
              onShow={r.spot ? () => viewer.current?.showSpot(r.spot as Spot) : undefined}
            />
          ))}
        </div>
      )}
    </article>
  );
}
