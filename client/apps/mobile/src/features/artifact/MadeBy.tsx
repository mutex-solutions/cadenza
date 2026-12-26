/** Under the title: who made the version on screen. Nothing on a server that doesn't say. */
import { useContext } from "react";
import { WritersContext } from "./writers";
import { versionBy } from "@cadenza/app-state";
import type { PostView, ThreadSummary } from "@cadenza/app-transport/api";
import { Text } from "../../ui/Text";

export function MadeBy(props: { posts: PostView[]; id: string | undefined; thread: ThreadSummary }) {
  const { who, owner } = useContext(WritersContext);
  const by = versionBy(props.posts, props.id, props.thread, who);
  if (!by) return null;
  // Only the owner is already named by the membership line below. Two people can have the same display name.
  const post = owner && props.posts.find((p) => p.id === props.id);
  const byOwner = post?.made_by?.kind === "owner" && !post.author;
  if (byOwner && !props.posts.some((p) => p.author)) return null;
  return (
    <>
      {" · "}
      <Text testID="artifact-made-by" accessibilityLabel={by}>
        {byOwner ? "By the owner" : by}
      </Text>
    </>
  );
}
