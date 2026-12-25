import { useEffect, useState } from "react";
import {
  agentLabel,
  answerWords,
  commentRecipient,
  placeFromQuery,
  postPages,
  postParts,
  wordsKey,
  stillThere,
  workVersion,
  type PostPart,
} from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { useAnswers } from "./cards/answers.ts";
import { GoesTo, orAskAgain, useGoes } from "./GoesTo.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";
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

/** A comment on one version: it goes to the agent that made that version, or for your own version to the artifact's. */
export function CommentDialog({
  post,
  posts,
  access,
  agent,
  notify,
  onClose,
}: {
  post: PostView;
  posts: PostView[];
  access: AccessData;
  agent: string;
  notify: Notify;
  onClose: () => void;
}) {
  const { client } = useServices();
  const answers = useAnswers();
  const [begun] = useState(() => answers.read(wordsKey.comment(post.id)).part);
  const goes = useGoes(commentRecipient(post, access.access));
  const failed = !!access.error && !access.access;
  useEffect(() => {
    // Who can get it couldn't be loaded with the page: asked again, or this could never be sent.
    if (failed) notify.changed();
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when it opens
  }, []);
  const version = workVersion(posts, post.id);
  const by = post.made_by?.agent ? agentLabel(post.made_by.agent) : agent;
  return (
    <WriteDialog
      keepAs={wordsKey.comment(post.id)}
      title="Comment"
      about={posts.length > 1 && version ? <p className="cz-hint">About version {version}</p> : undefined}
      warning={post.id === posts[posts.length - 1]?.id ? undefined : answerWords.olderVersion(version)}
      placeholder="What should change?"
      hint={goes.to ? <GoesTo goes={goes} /> : `${by} reads it the next time it checks.`}
      action="Add comment"
      disabled={!goes.ready}
      parts={partsToPick(post, begun)}
      onClose={onClose}
      onSend={async (text, part, once) => {
        const to = goes.session ? { session_id: goes.session } : {};
        const what = part ? { kind: "comment", text, spot: part.spot } : { kind: "note", text };
        const body = once({ post_id: post.id, ...what, ...to });
        const out = stillThere(await orAskAgain(() => client.call("add-reply", { body }), notify.changed));
        onClose();
        notify.done("Comment added", () => client.call("reply-take-back", { params: { id: out.reply } }));
      }}
    />
  );
}
