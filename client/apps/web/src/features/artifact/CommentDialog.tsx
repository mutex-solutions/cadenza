import { useEffect } from "react";
import { agentLabel, answerWords, commentRecipient, wordsKey, workVersion } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { GoesTo, orAskAgain, useGoes } from "./GoesTo.tsx";
import type { Notify } from "./notify.ts";
import type { AccessData } from "./useArtifactAccess.ts";
import { WriteDialog } from "./WriteDialog.tsx";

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
      onClose={onClose}
      onSend={async (text) => {
        const to = goes.session ? { session_id: goes.session } : {};
        const body = { post_id: post.id, kind: "note", text, ...to };
        const out = await orAskAgain(() => client.call("add-reply", { body }), notify.changed);
        onClose();
        notify.done("Comment added", () => client.call("reply-take-back", { params: { id: out.reply } }));
      }}
    />
  );
}
