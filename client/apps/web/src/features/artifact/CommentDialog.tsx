import { useContext, useEffect, useState, type ReactNode } from "react";
import {
  agentLabel,
  answerWords,
  commentRecipient,
  commentSaid,
  describeSpot,
  draftSpot,
  placeFromQuery,
  postPages,
  postParts,
  spotOnPart,
  whileSendingComment,
  wordsKey,
  stillThere,
  workVersion,
  type CommentPlace,
  type PostPart,
} from "@cadenza/app-state";
import type { PostView, Spot } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useAnswers } from "./cards/answers.ts";
import { computerOf, GoesTo, orAskAgain, useGoes } from "./GoesTo.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";
import { WritersContext } from "./writers.ts";
import { WriteDialog } from "./WriteDialog.tsx";

/**
 * The parts of the page on screen, for a comment on one of them, and the one that words still here were begun on, which
 * may be on another page. None on a version without pages.
 */
function partsToPick(post: PostView, begun: string | null | undefined): PostPart[] {
  const pages = postPages(post);
  const page = pages.find((p) => p.id === placeFromQuery(location.search)?.page) ?? pages[0];
  return page ? postParts(post).filter((p) => p.key === begun || (p.spot.block && page.parts.includes(p.spot.block))) : [];
}

/** What a comment is about when its button was pressed: a part of the version, or a heading of its text. */
interface On {
  place: CommentPlace;
  /** The part's name, and the same as a title. */
  name: string;
  title: string;
  shortTitle?: string;
  /** The comments that are there already. */
  above: ReactNode;
  /** Lets the person point at one spot of a picture. */
  onPoint?: () => void;
}

/** The exact spot on the part, when one was pointed at. */
function spotLine({ spot }: CommentPlace, post: PostView): ReactNode {
  return spot && spotOnPart(spot) && <p className="cz-hint">On {describeSpot(spot, post)}</p>;
}

/** A comment on one version: it goes to the agent that made that version, or for your own version to the artifact's. */
export function CommentDialog({
  post,
  posts,
  access,
  agent,
  notify,
  on,
  spot,
  edge,
  onClose,
}: {
  post: PostView;
  posts: PostView[];
  access: AccessData;
  agent: string;
  notify: Notify;
  /** The place it is about; without one the dialog lists the parts of a version with pages. */
  on?: On;
  /** What it is about, when that was pointed at already; else the dialog lists the parts. */
  spot?: Spot;
  /** The end of the screen away from that spot, when it is on screen. */
  edge?: "top" | "bottom";
  onClose: () => void;
}) {
  const { client } = useServices();
  const answers = useAnswers();
  // Words and files for one part never stand in the comment on another, or on the version.
  const at = on ? draftSpot(on.place) : spot;
  const keepAs = at ? wordsKey.spot(post.id, at) : wordsKey.comment(post.id);
  const [begun] = useState(() => answers.read(keepAs).part);
  const { owner, reader } = useContext(WritersContext);
  // Who else can get it is only told to the owner; somebody else's goes to the artifact's agent, or its owner reads it.
  const goes = useGoes(commentRecipient(post, access.access ?? (owner && {}), reader));
  const failed = !!access.error && !access.access;
  useEffect(() => {
    // Who can get it couldn't be loaded with the page: asked again, or this could never be sent.
    if (failed) notify.changed();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when it opens
  }, []);
  const version = workVersion(posts, post.id);
  const by = post.made_by?.agent ? agentLabel(post.made_by.agent) : agent;
  const about = posts.length > 1 && version ? <p className="cz-hint">About version {version}</p> : undefined;
  const who = goes.to ? <GoesTo goes={goes} /> : <p className="cz-hint">{`${by} reads it the next time it checks.`}</p>;
  return (
    <WriteDialog
      keepAs={keepAs}
      pointed={at}
      title={on?.title ?? "Comment"}
      shortTitle={on?.shortTitle}
      edge={edge}
      field={on && `Comment on ${on.name}`}
      about={
        on ? (
          <>
            {on.above}
            {spotLine(on.place, post) || about}
          </>
        ) : spot ? (
          <p className="cz-hint">On {describeSpot(spot, post)}</p>
        ) : (
          about
        )
      }
      warning={post.id === posts[posts.length - 1]?.id ? undefined : answerWords.olderVersion(version)}
      placeholder={on ? "Write a comment" : "What should change?"}
      hint={
        <>
          {on?.onPoint && (
            <button type="button" className="cz-link cz-point" onClick={on.onPoint}>
              {on.place.spot && spotOnPart(on.place.spot) ? "Point again" : "Point at a spot"}
            </button>
          )}
          {who}
        </>
      }
      action="Send"
      disabled={!goes.ready}
      parts={at ? [] : partsToPick(post, begun)}
      onClose={onClose}
      computer={computerOf(goes, by)}
      onSend={async (text, part, once, files, more) => {
        const to = goes.session ? { session_id: goes.session } : {};
        const pointedAt = spot ?? part?.spot;
        const said = text ? { text } : {};
        const what = on ? commentSaid(on.place, text) : pointedAt ? { kind: "comment", text, spot: pointedAt } : { kind: "note", ...said };
        const body = once({ post_id: post.id, ...what, ...(files.length ? { files } : {}), ...more, ...to });
        const out = stillThere(
          await whileSendingComment(body.send_id, () => orAskAgain(() => client.call("add-reply", { body }), notify.changed)),
        );
        onClose();
        notify.done("Comment added", () => client.call("reply-take-back", { params: { id: out.reply } }));
      }}
    />
  );
}
