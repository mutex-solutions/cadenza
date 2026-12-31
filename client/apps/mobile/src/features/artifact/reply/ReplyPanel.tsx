/** The reply sheet over an artifact: the open question you are at, reviews and a note form on one fixed version. */
import { type ComponentRef, useContext, useEffect, useRef, useState } from "react";
import { useSafeAreaInsets } from "react-native-safe-area-context";
import { ScrollView, StyleSheet, View } from "react-native";
import { Text } from "../../../ui/Text";
import { S } from "@cadenza/strings";
import { correctedReplies, hasReader, workVersion, type PagePlace } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { FORM_MAX_WIDTH } from "../../../lib/layout";
import { MONO, useTheme } from "../../../theme";
import { Button } from "../../../ui/Button";
import { SheetModal } from "../../../ui/SheetModal";
import { useSheetOpen } from "../../../ui/sheetsOpen";
import type { Questions } from "../questions/useQuestions";
import { ReviewCard } from "../ReviewCard";
import { UnsentCard } from "../UnsentCard";
import { useUnsent } from "../useWords";
import { WritersContext } from "../writers";
import { QuestionCard } from "./QuestionCard";
import { ReplyForm } from "./ReplyForm";
import { SentReply } from "./SentReply";

/** How much shows above the reply it opens at. */
const ABOVE = 14;

interface Props {
  /** What you may do with it, when it is somebody else's: what was sent may be another person's. */
  role?: string;
  view: ThreadView;
  /** The version on screen: a note is about it. The latest without one. */
  postId?: string;
  questions: Questions;
  visible: boolean;
  /** The reply it opens at: a tapped pin's. */
  at?: string;
  onClose: () => void;
  onSent: () => void;
  /** Shows the page and part a reply is pinned to. */
  onShow?: (postId: string, place: PagePlace) => void;
}

export function ReplyPanel(props: Props) {
  const { colors } = useTheme();
  const insets = useSafeAreaInsets();
  const { view, role } = props;
  const { owner } = useContext(WritersContext);
  const viewsOnly = role !== undefined && role !== "edit";
  const alone = role === undefined && !view.replies.some((r) => r.author);
  const sent = alone ? "Your replies" : S.member.said;
  // The questions themselves are on the version, with their place and the queue. Here is the one you are at, to answer
  // with files; a proposal takes none.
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
  const unsent = useUnsent(view, undefined, owner);
  const scroll = useRef<ComponentRef<typeof ScrollView>>(null);
  useSheetOpen(props.visible);
  // What is above may still grow, so it is kept in place until the person touches the sheet.
  const touched = useRef(false);
  useEffect(() => {
    touched.current = false;
  }, [props.visible, props.at]);
  const goTo = (y: number) => {
    if (!touched.current) scroll.current?.scrollTo({ y: Math.max(0, y - ABOVE), animated: false });
  };
  return (
    <SheetModal
      visible={props.visible}
      animationType="slide"
      onRequestClose={props.onClose}
      onClose={props.onClose}
      supportedOrientations={["portrait", "landscape"]}
    >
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
              {viewsOnly ? sent : S.menu.reply}
            </Text>
            <Button title="Close" onPress={props.onClose} />
          </View>
          <ScrollView
            ref={scroll}
            testID="reply-scroll"
            onTouchStart={() => (touched.current = true)}
            contentContainerStyle={{ padding: 14, paddingBottom: 48 }}
            keyboardShouldPersistTaps="handled"
          >
            {reviews.map((q) => (
              <ReviewCard
                key={q.id}
                threadId={view.thread.id}
                q={q}
                agent={q.asked_by?.agent ?? view.thread.agent}
                latestPostId={lastPost?.id}
                posts={view.posts}
                onDone={props.onSent}
                questions={props.questions}
              />
            ))}
            {at && !at.q.proposal_html ? (
              <QuestionCard key={at.q.id} q={at.q} mine={role === undefined} colors={colors} onSent={props.onSent} />
            ) : null}
            {unsent.map((u) => (
              <UnsentCard key={u.key} unsent={u} />
            ))}
            {/* A pin opens the sheet on any version; a new note is offered only where the menu offers Reply. */}
            {target && !viewsOnly && hasReader(view, target) ? (
              <ReplyForm post={target} version={workVersion(view.posts, target.id)} stale={stale} onSent={props.onSent} colors={colors} />
            ) : null}
            {view.replies.length && !viewsOnly ? <Text style={[styles.section, { color: colors.muted }]}>{sent}</Text> : null}
            {view.replies.map((r) => (
              <View key={r.id} testID={`reply-${r.id}`} onLayout={r.id === props.at ? (e) => goTo(e.nativeEvent.layout.y) : undefined}>
                <SentReply
                  reply={r}
                  post={view.posts.find((p) => p.id === r.post)}
                  received={role !== undefined}
                  corrected={corrected.has(r.id) ? view.replies.filter((x) => x.question === r.question).at(-1) : undefined}
                  opened={r.id === props.at}
                  onShow={props.onShow && r.post ? (place) => props.onShow?.(r.post ?? "", place) : undefined}
                  colors={colors}
                />
              </View>
            ))}
          </ScrollView>
        </View>
      </View>
    </SheetModal>
  );
}

const styles = StyleSheet.create({
  top: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
    gap: 10,
    padding: 10,
    borderBottomWidth: StyleSheet.hairlineWidth,
  },
  h: { flexShrink: 1, fontFamily: MONO, fontSize: 18, fontWeight: "700", marginLeft: 6 },
  section: { fontFamily: MONO, fontSize: 13, marginVertical: 8 },
});
