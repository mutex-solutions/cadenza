import { DrawingActions, isExported } from "../drawing/actions.ts";
import { convertButton } from "../drawing/convertButton.ts";
import { drawingsIn, inlineEdit } from "../drawing/inlineEdit.ts";
import { useServices } from "../../../app/services.tsx";
import { usePaper } from "../drawing/paper.ts";
import { useAppTheme } from "../../../app/useAppTheme.ts";
import { useContext, useEffect, useLayoutEffect, useRef } from "react";
import { drawingPicture, headingCounts, isAnothers, isDrawingFile, pinnedReplies, postPages } from "@cadenza/app-state";
import type { PostView, ReplyView, Spot } from "@cadenza/app-transport/api";
import {
  backCloses,
  commentHeadings,
  glide,
  drawing,
  loadMissed,
  loadThrough,
  pagesInAddress,
  renderPost,
  type CommentsHost,
  type HeadingButtons,
  type Marker,
  type Markdown,
  type PostViewer,
  type View,
} from "@cadenza/viewer";
import { useFileLinks } from "../member/useMembership.ts";
import { untilLoaded } from "../../../app/staleChunks.ts";
import { Html } from "./Html.tsx";
import { inlineNames, placeInlineFiles } from "./inlineFiles.ts";
import { barBottom, watchBars } from "./pagesHost.ts";
import { useRetryWhenBack } from "../useRetryWhenBack.ts";
import { WritersContext } from "../writers.ts";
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

/** The host of the parts' buttons, beside those at the headings of the text above them. */
function withText(host: CommentsHost, text: HeadingButtons | undefined): CommentsHost {
  return text ? { ...host, taken: text.labels } : host;
}

/** The text of a post that is a filled note: it names its files as a canvas's own text does. */
function noteHtml(post: PostView): string {
  const slots = post.attachments.flatMap((a) => (a.template === "note" && (a.data as Partial<View> | undefined)?.slots) || []);
  return slots.map((slot) => (slot.value as Partial<Markdown> | undefined)?.html ?? "").join("");
}

function visibleAttachments(post: PostView, hasInline: boolean, opened: boolean) {
  const inline = inlineNames((post.summary_html ?? "") + noteHtml(post));
  if (hasInline)
    for (const { file } of post.attachments) {
      if (file && isDrawingFile(file) && (inline.has(file.name) || inline.has(`cadenza-file:${file.sha256}`)))
        for (const ext of ["png", "webp"]) inline.add(`drawing-${file.sha256}.${ext}`);
    }
  // An opened drawing is its picture; Edit as drawing reaches the rest. One drawn here is shown as drawings are.
  const files =
    opened && isExported(post.attachments) && !post.attachments[1]?.file?.drawing ? post.attachments.slice(0, 1) : post.attachments;
  const shown = files.filter((a) => !(a.file && !a.file.block && (inline.has(a.file.name) || inline.has(`cadenza-file:${a.file.sha256}`))));
  return { inline, shown };
}

/**
 * The drawing a post is. An agent can post just the scene: it has no picture metadata until an editor opens it.
 * @internal Exported for its tests.
 */
export function sceneOf(post: PostView, isDrawing: boolean) {
  return post.attachments.find(({ file: f }) => f?.drawing || (isDrawing && f && isDrawingFile(f)))?.file;
}

/**
 * The text over a post. Of a drawing it is what somebody wrote beside it: the words inside it have no HTML, but in
 * a copy or an opened file they come as this post's text, and nobody says which they are.
 */
function textOver(post: PostView, scene: boolean, isDrawing: boolean) {
  return !scene || (isDrawing && post.summary) ? post.summary_html : undefined;
}

/** One post: its title, summary and attachments (drawn by the shared viewer), then the replies on it. */
export function PostCard({
  post,
  replies,
  latest = true,
  onViewer,
  threadTitle,
  comments,
  pictures,
  staticBlocks,
}: {
  staticBlocks?: boolean;
  post: PostView;
  /** Whether it is the newest version, the one an address without a version is about. */
  latest?: boolean;
  /** The artifact's title above: a post with the same title doesn't repeat it. */
  threadTitle?: string;
  replies: ReplyView[];
  /** The comment button of each part; none where nobody would get a comment. */
  comments?: CommentsHost;
  onViewer: (postId: string, v: PostViewer | null, page?: string) => void;
  /** Hears of an opened picture, and writes the comments on one. */
  pictures: Pictures;
}) {
  const resolveFile = useFileLinks();
  const mode = useAppTheme();
  const app = useServices();
  useRetryWhenBack(true, loadMissed);
  const actions = useContext(DrawingActions);
  const convert = actions?.convert;
  const source = sceneOf(post, !!actions?.drawing);
  const scene = !!source;
  const above = textOver(post, scene, !!actions?.drawing);
  const keep = !!source && !source.drawing?.svg && actions?.edit;
  const kept = useRef(false);
  const hasInline = post.attachments.some((a) => a.file && isDrawingFile(a.file)) && !scene;
  const dark = (scene || hasInline) && mode === "dark";
  const paper = usePaper(dark);
  const inlinePreviews = useRef(new Map<string, ReturnType<typeof drawing>>());
  const editInline = hasInline && actions?.note && (actions.pending ? "pending" : actions.edit);
  const box = useRef<HTMLDivElement>(null);
  const placeInNotes = useRef<() => void>(undefined);
  const summary = useRef<HTMLDivElement>(null);
  const { inline, shown } = visibleAttachments(post, hasInline, !!actions?.opened && !!convert);
  const viewer = useRef<PostViewer | null>(null);
  const headings = useRef<HeadingButtons>(undefined);
  const host = useRef(comments);
  const isLatest = useRef(latest);
  useEffect(() => {
    isLatest.current = latest;
    host.current = comments;
  }, [latest, comments]);
  const over = useRef(pictures);
  useEffect(() => {
    over.current = pictures;
  }, [pictures]);
  const readOnly = !!comments?.readOnly?.();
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
    // What you may do can change, or be known only later: it is asked at each use.
    const buttons = comments && {
      ...comments,
      open: (at: Parameters<CommentsHost["open"]>[0]) => host.current?.open(at),
      readOnly: () => !!host.current?.readOnly?.(),
    };
    const text = summary.current?.querySelector<HTMLElement>(".post-summary");
    headings.current = buttons && text ? commentHeadings(text, buttons, !shown.length) : undefined;
    const picture = source
      ? drawing(
          // The text above is read already, so the picture has its name only.
          { ...post, ...(above ? { summary: undefined } : {}), attachments: shown },
          dark,
          resolveFile,
          async () => {
            const { preview } = await import("../drawing/preview.ts");
            const save = keep && !kept.current && actions ? actions : undefined;
            if (save) kept.current = true;
            return preview(app, source, resolveFile, dark, save);
          },
          paper,
        )
      : undefined;
    const v = renderPost(el, picture?.attachments ?? shown, {
      resolveFile:
        picture?.resolveFile ??
        ((hash, name, again) => inlinePreviews.current.get(hash)?.resolveFile(hash, name, again) ?? resolveFile(hash, name, again)),
      away: () => app.sync.getState().connection === "offline",
      staticBlocks,
      blockRoot: text,
      pageFrame: "/page-frame.html",
      editDiagram:
        convert && actions
          ? (source) =>
              convertButton(source, () =>
                actions.open({ title: actions.copyTitle(), resolve: resolveFile, diagram: { source, post: post.id } }),
              )
          : undefined,
      followsLook: true,
      onMarkerClick: (id) => document.getElementById(`reply-${id}`)?.scrollIntoView({ behavior: glide(), block: "center" }),
      ...(pages
        ? {
            pages: {
              ...pages.host,
              onMove: (move) => {
                pages.host.onMove?.(move);
                if (viewer.current) onViewer(post.id, viewer.current, move.page);
              },
            },
          }
        : {}),
      media: {
        back: (close) => backCloses(close),
        onOpen: (on) => over.current.onOpen(on),
        get comment() {
          return over.current.comment && (async (spot: Spot) => over.current.comment?.(post.id, spot));
        },
      },
      ...(buttons ? { comments: withText(buttons, headings.current) } : {}),
    });
    viewer.current = v;
    placeInNotes.current?.();
    onViewer(post.id, v, pages?.host.at?.page ?? first);
    return () => {
      onViewer(post.id, null);
      viewer.current = null;
      pages?.stop();
      headings.current?.remove();
      v.destroy();
      picture?.close();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- posts are final: the attachments never change for an id
  }, [post.id, dark, paper, convert, keep, staticBlocks]);

  // Before the text is first painted: a drawing's room and its button are there from the start.
  useLayoutEffect(() => {
    const el = summary.current;
    const previews = inlinePreviews.current;
    const marks: (() => void)[] = [];
    const all = post.attachments.flatMap((a) => a.file ?? []);
    const files = post.attachments.flatMap((a) => {
      const file = a.file;
      if (!file || file.block) return [];
      if (!hasInline || !(el || inline.size) || !isDrawingFile(file)) return [file];
      const image = drawing(
        { ...post, attachments: [a] },
        dark,
        resolveFile,
        async () => {
          const { preview } = await import("../drawing/preview.ts");
          return preview(app, file, resolveFile, dark);
        },
        paper,
      );
      previews.set(file.sha256, image);
      const { width, height } = file.width && file.height ? file : (drawingPicture(all, file) ?? file);
      return [{ ...file, type: "image/png", drawn: true, width, height }];
    });
    if (el && editInline && actions)
      for (const [img, file] of drawingsIn(el, all, post.summary ?? "")) marks.push(inlineEdit(img, file, actions, resolveFile, app));
    const attachmentOf = (sha: string) => post.attachments.find((a) => a.file?.sha256 === sha)?.index;
    const place = (root: HTMLElement) =>
      void placeInlineFiles(
        root,
        files,
        (hash, name) => previews.get(hash)?.resolveFile(hash, name) ?? resolveFile(hash, name),
        (all, at, without) =>
          viewer.current?.openFiles(
            all.map((p) => ({ ...p, attachment: attachmentOf(p.file.sha256) })),
            at,
            without,
          ),
      );
    if (el && inline.size) place(el);
    // The viewer draws a filled note later, and again whenever it draws the post.
    placeInNotes.current = () => {
      if (inline.size) box.current?.querySelectorAll<HTMLElement>('[data-template="note"]').forEach(place);
    };
    return () => {
      for (const image of previews.values()) image?.close();
      previews.clear();
      marks.forEach((off) => off());
      el?.querySelectorAll(".draw-inline").forEach((added) => added.remove());
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once per post: the html and files don't change
  }, [post.id, editInline, dark, paper]);

  useEffect(() => {
    viewer.current?.setMarkers(markers);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- markerKey stands for markers, which is a new array each render
  }, [markerKey, post.id, readOnly, dark, paper, convert, keep]);

  // One note in the place of another changes neither the pins nor how many replies there are.
  useEffect(() => {
    const counts = headingCounts(replies, post.id);
    headings.current?.show(counts);
    viewer.current?.countHeadings(counts);
  }, [replies, post.id, readOnly]);

  const { who } = useContext(WritersContext);
  const others = replies.some((r) => isAnothers(who(r)));
  const labels = new Map(markers.map((m) => [m.id, m.label]));
  return (
    <article className="post" id={`post-${post.id}`} aria-labelledby={`post-title-${post.id}`}>
      <div className={post.title.trim() === threadTitle?.trim() ? "post-head sr-only" : "post-head"}>
        <h2 id={`post-title-${post.id}`} lang={post.lang}>
          {post.title}
        </h2>
      </div>
      {above && (
        <div key={(dark ? paper : "") + String(editInline)} ref={summary} lang={post.lang}>
          <Html className="post-summary" html={above} tableName={post.title} />
        </div>
      )}
      <div className={scene ? "post-body draw-picture" : "post-body"} lang={post.lang} ref={box} />
      {replies.length > 0 && (
        <div className="post-replies" aria-label={others ? "Replies on this post" : "Your replies on this post"}>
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
