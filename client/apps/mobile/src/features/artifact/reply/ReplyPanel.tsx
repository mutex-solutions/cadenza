/** The reply sheet over an artifact: the open question you are at, reviews and a note form on one fixed version. */
import { useEffect, useState } from "react";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { Modal, ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../../ui/Text";
import { S } from "@cadenza/strings";
import { correctedReplies, workVersion, type PagePlace } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { FORM_MAX_WIDTH } from "../../../lib/layout";
import { useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import type { Questions } from "../questions/useQuestions";
import { ReviewCard } from "../ReviewCard";
import { UnsentCard } from "../UnsentCard";
import { useUnsent } from "../useWords";
import { QuestionCard } from "./QuestionCard";
import { ReplyForm } from "./ReplyForm";
import { SentReply } from "./SentReply";

interface Props {
  view: ThreadView;
  /** The version on screen: a note is about it. The latest without one. */
  postId?: string;
  questions: Questions;
  visible: boolean;
  onClose: () => void;
  onSent: () => void;
  /** Shows the page and part a reply is pinned to. */
  onShow?: (postId: string, place: PagePlace) => void;
}

export function ReplyPanel(props: Props) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const { view } = props;
  // The questions themselves are on the version, with their place and the queue. Here is the one you are at, to answer
  // with photos; a proposal takes none.
  const { asked, current: atId } = props.questions;
  const at = asked.find((a) => a.q.id === atId && a.state === "open") ?? asked.find((a) => a.state === "open");
  const lastPost = view.posts[view.posts.length - 1];
  // The post the form opened on stays fixed, so a round arriving while the
  // owner writes does not silently retarget work to a post they haven't seen.
  const [postId, setPostId] = useState<string | null>(null);
  useEffect(() => {
    if (!props.visible) {
      setPostId(null);
      return;
    }
    setPostId((current) => current ?? props.postId ?? lastPost?.id ?? null);
  }, [props.visible, props.postId, lastPost?.id]);
  const targetId = postId ?? props.postId ?? lastPost?.id;
  const target = view.posts.find((p) => p.id === targetId);
  // Only of the version you opened this on: its comments go along, and you see what you approve.
  const reviews = view.questions.filter((q) => q.status === "open" && q.review && (q.post_id || lastPost?.id) === targetId);
  const stale = !!target && !!lastPost && target.id !== lastPost.id;
  const corrected = correctedReplies(view.replies);
  const unsent = useUnsent(view);
  return (
    <Modal visible={props.visible} animationType="slide" onRequestClose={props.onClose} supportedOrientations={["portrait", "landscape"]}>
      <View
        testID="reply-safe-area"
        style={{
          flex: 1,
          backgroundColor: colors.bg,
          paddingTop: insets.top,
          paddingBottom: insets.bottom,
          paddingLeft: insets.left,
          paddingRight: insets.right,
        }}
      >
        {/* On tablets and unfolded foldables the panel is a centred column, not stretched across. */}
        <View
          style={{
            flex: 1,
            width: "100%",
            maxWidth: FORM_MAX_WIDTH + 120,
            alignSelf: "center",
          }}
        >
          <View style={[styles.top, { borderBottomColor: colors.line }]}>
            <Text accessibilityRole="header" style={[styles.h, { color: colors.text }]}>
              {S.menu.reply}
            </Text>
            <Button title="Close" onPress={props.onClose} />
          </View>
          <ScrollView contentContainerStyle={{ padding: 14, paddingBottom: 48 }} keyboardShouldPersistTaps="handled">
            {reviews.map((q) => (
              <ReviewCard
                key={q.id}
                q={q}
                agent={q.asked_by?.agent ?? view.thread.agent}
                latestPostId={lastPost?.id}
                posts={view.posts}
                onDone={props.onSent}
                questions={props.questions}
              />
            ))}
            {at && !at.q.proposal_html ? <QuestionCard key={at.q.id} q={at.q} colors={colors} onSent={props.onSent} /> : null}
            {unsent.map((u) => (
              <UnsentCard key={u.key} unsent={u} />
            ))}
            {target ? (
              <ReplyForm post={target} version={workVersion(view.posts, target.id)} stale={stale} onSent={props.onSent} colors={colors} />
            ) : null}
            {view.replies.length ? <Text style={[styles.section, { color: colors.muted }]}>Your replies</Text> : null}
            {view.replies.map((r) => (
              <SentReply
                key={r.id}
                reply={r}
                post={view.posts.find((p) => p.id === r.post)}
                corrected={corrected.has(r.id)}
                onShow={props.onShow && r.post ? (place) => props.onShow?.(r.post ?? "", place) : undefined}
                colors={colors}
              />
            ))}
          </ScrollView>
        </View>
      </View>
    </Modal>
  );
}

const styles = StyleSheet.create({
  top: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    padding: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  h: { fontSize: 18, fontWeight: "700", marginLeft: 6 },
  section: { fontSize: 13, marginVertical: 8 },
});
