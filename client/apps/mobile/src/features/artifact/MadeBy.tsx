/** Under the title: who made the version on screen. Nothing on a server that doesn't say. */
import { versionBy } from "@cadenza/app-state";
import type { PostView, ThreadSummary } from "@cadenza/app-transport/api";
import type { StyleProp, TextStyle } from "react-native";
import { Text } from "../../ui/Text";

export function MadeBy(props: { posts: PostView[]; id: string | undefined; thread: ThreadSummary; style: StyleProp<TextStyle> }) {
  const by = versionBy(props.posts, props.id, props.thread);
  return by ? (
    <Text testID="artifact-made-by" style={props.style}>
      {by}
    </Text>
  ) : null;
}
