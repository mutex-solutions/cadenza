import { useMemo, useState, useSyncExternalStore } from "react";
import { StyleSheet, View } from "react-native";
import { answerWords, begunComments, workVersion, type BegunComment } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { unsent } from "../../lib/unsent";
import { useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Sheet } from "../../ui/Sheet";
import { Row } from "./questions/WaitingRow";
import { useWordsStore } from "./useWords";

interface Props {
  /** None while it opens, and where you can only view: nothing can be sent there. */
  view: ThreadView | undefined;
  /** A comment is being written. */
  held: boolean;
  onOpen: (comment: BegunComment) => void;
}

/** Says that comments begun here, or that failed, were not sent, and opens them again where they were written. */
export function CommentsNotSent({ view, held, onOpen }: Props) {
  const { colors } = useTheme();
  const store = useWordsStore();
  const [listed, setListed] = useState(false);
  const now = useSyncExternalStore(unsent.subscribe, () => JSON.stringify(view ? begunComments(view, store.read) : []));
  // While one is being written (held) the line stays as it was: the page under the sheet doesn't jump.
  const [shown, setShown] = useState(now);
  if (!held && shown !== now) setShown(now);
  const comments = useMemo(() => JSON.parse(shown) as BegunComment[], [shown]);
  const [first] = comments;
  if (!view || !first) return null;
  const line = answerWords.commentsNotSent(comments.length);
  const several = comments.length > 1;
  return (
    <View style={[styles.bar, { borderBottomColor: colors.line }]}>
      <LinkButton
        testID="comments-not-sent"
        label={`${line} · Show`}
        accessibilityLabel={`${line}. Show ${several ? "them" : "it"}`}
        onPress={() => (several ? setListed(true) : onOpen(first))}
      />
      <Sheet visible={listed && several} title={line} onClose={() => setListed(false)} testID="comments-not-sent-sheet">
        {comments.map((c) => (
          <Row
            key={c.key}
            title={c.text}
            line={[`On ${c.about}`, view.posts.length > 1 && `version ${workVersion(view.posts, c.postId)}`].filter(Boolean).join(" · ")}
            onPress={() => {
              setListed(false);
              onOpen(c);
            }}
          />
        ))}
      </Sheet>
    </View>
  );
}

const styles = StyleSheet.create({
  bar: { flexDirection: "row", paddingHorizontal: 14, borderBottomWidth: StyleSheet.hairlineWidth },
});
