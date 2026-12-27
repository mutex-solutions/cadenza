import { commentsOn, isPicture, placeName, postParts, samePart, type CommentPlace } from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { CommentDialog } from "../CommentDialog.tsx";
import type { Notify } from "../notify.ts";
import { markersFor } from "../post/PostCard.tsx";
import { ReplyItem } from "../post/ReplyItem.tsx";
import { Dialog } from "../ui/Dialog.tsx";
import type { AccessData } from "../useArtifactAccess.ts";

/** The newest comment is the last, next to the field. */
const toNewest = (list: HTMLElement | null) => {
  if (list) list.scrollTop = list.scrollHeight;
};

/** The comments on one place of a version, with the field for another one, or only to read. */
export default function BlockComments({
  place,
  post,
  posts,
  replies,
  drawing,
  readOnly,
  access,
  agent,
  notify,
  onPoint,
  onClose,
}: {
  place: CommentPlace;
  post: PostView;
  posts: PostView[];
  /** The replies on that version. */
  replies: ReplyView[];
  drawing: boolean;
  readOnly: boolean;
  access: AccessData;
  agent: string;
  notify: Notify;
  /** Lets the person point at a spot on the picture, and opens this again for it. */
  onPoint: () => void;
  onClose: () => void;
}) {
  const pins = new Map(markersFor(replies).map((m) => [m.id, m.label]));
  const said = commentsOn(replies, post.id, place);
  const part = place.spot && postParts(post).find((p) => samePart(p.spot, place.spot ?? p.spot));
  const name = part?.label ?? placeName(place);
  const title = name.charAt(0).toUpperCase() + name.slice(1);
  const list = said.length > 0 && (
    <div className="cz-comments" role="group" aria-label={`Comments on ${name}`} ref={toNewest}>
      {said.map((r) => (
        <ReplyItem key={r.id} reply={r} post={post} marker={pins.get(r.id)} listed={place} />
      ))}
    </div>
  );
  if (readOnly)
    return (
      <Dialog title={title} onClose={onClose}>
        {list || <p className="cz-hint">No comments.</p>}
      </Dialog>
    );
  return (
    <CommentDialog
      post={post}
      posts={posts}
      access={access}
      agent={agent}
      notify={notify}
      onClose={onClose}
      on={{
        place,
        name,
        title,
        shortTitle: part?.heading,
        above: list,
        onPoint: (drawing && place.spot) || isPicture(post, place) ? onPoint : undefined,
      }}
    />
  );
}
