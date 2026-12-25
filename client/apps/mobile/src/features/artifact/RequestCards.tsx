import { StyleSheet, View } from "react-native";
import { artifactCards, commentsElsewhere, commentsElsewhereLine, elsewhereLine, waitingElsewhere, workVersion } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { useOpeningTap } from "../../ui/useOpeningTap";
import { AccessCard } from "./AccessCard";
import { AnsweredCard } from "./AnsweredCard";
import { PublishCards } from "./PublishCards";
import { TopQuestions } from "./questions/TopQuestions";
import type { Questions } from "./questions/useQuestions";
import { ReviewCard } from "./ReviewCard";
import { UnsentCard } from "./UnsentCard";
import type { useArtifactRequests } from "./useArtifactRequests";
import { useUnsent } from "./useWords";

/** The cards above a version: what an agent asks about it, what you said, and a line for each version that still waits. */
export function RequestCards(props: {
  view: ThreadView;
  /** The version shown: cards belong to it. */
  postId?: string;
  questions: Questions;
  requests: ReturnType<typeof useArtifactRequests>;
  onChanged: () => void;
  onVersion: (id: string) => void;
  onComment?: () => void;
  onList: () => void;
  /** Hears where the questions about the whole version start, and how tall they are. */
  onTop: (y: number, height: number) => void;
}) {
  const { colors } = useTheme();
  const { view, postId, questions, requests: req, onChanged } = props;
  const { posts, thread } = view;
  const cards = artifactCards(view, postId);
  const unsent = useUnsent(view, postId);
  // When a card goes, the next one's Allow moves up under the finger.
  const above = cards.reviews.length + questions.top.cards.length + cards.answered.length + req.requests.length;
  const opening = useOpeningTap(`${above} ${req.requests.map((r) => r.id).join()}`);
  return (
    <>
      {cards.reviews.map((q) => (
        <ReviewCard
          key={q.id}
          q={q}
          agent={q.asked_by?.agent ?? thread.agent}
          latestPostId={posts[posts.length - 1]?.id}
          posts={posts}
          onDone={onChanged}
          questions={questions}
          onComment={props.onComment}
        />
      ))}
      <TopQuestions
        questions={questions}
        answered={cards.answered}
        agent={thread.agent}
        posts={posts}
        onDone={onChanged}
        onList={props.onList}
        onLayout={(e) => props.onTop(e.nativeEvent.layout.y, e.nativeEvent.layout.height)}
      />
      {unsent.map((u) => (
        <UnsentCard key={u.key} unsent={u} />
      ))}
      {cards.answered
        .filter((c) => c.question.review)
        .map((c) => (
          <AnsweredCard key={c.reply.id} card={c} agent={c.reply.to?.agent ?? thread.agent} posts={posts} onDone={onChanged} />
        ))}
      {waitingElsewhere(view, postId).map((w) => {
        const p = w.post;
        return (
          <Text
            key={p?.id ?? "gone"}
            accessibilityRole={p ? "button" : undefined}
            onPress={p ? () => props.onVersion(p.id) : undefined}
            style={[styles.note, { color: colors.text2 }]}
          >
            {elsewhereLine(w, workVersion(posts, p?.id), !!p)}
            {p ? " · Show" : ""}
          </Text>
        );
      })}
      {commentsElsewhere(view, postId, questions.store.read).map((p) => (
        <Text
          key={p.id}
          testID="comments-elsewhere"
          accessibilityRole="button"
          onPress={() => props.onVersion(p.id)}
          style={[styles.note, { color: colors.text2 }]}
        >
          {commentsElsewhereLine(workVersion(posts, p.id))} · Show
        </Text>
      ))}
      <View {...opening}>
        {req.requests.map((r) => (
          <AccessCard key={r.id} req={r} session={req.sessionOf(r.session_id)} onDone={() => void req.reload()} />
        ))}
      </View>
      <PublishCards req={req} above={above} />
    </>
  );
}

const styles = StyleSheet.create({ note: { fontFamily: MONO, fontSize: 14, padding: 16 } });
