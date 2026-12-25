import { StyleSheet, View, type LayoutChangeEvent } from "react-native";
import type { AnsweredCard as Answered } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../../theme";
import { Text } from "../../../ui/Text";
import { AnsweredCard } from "../AnsweredCard";
import { AskedCard } from "./AskedCard";
import type { Questions } from "./useQuestions";

/** The questions about the whole version: one at a time, however many there are, then the ones that are done. */
export function TopQuestions(props: {
  questions: Questions;
  answered: Answered[];
  agent: string;
  posts: PostView[];
  onDone: () => void;
  onList: () => void;
  onLayout: (e: LayoutChangeEvent) => void;
}) {
  const { colors } = useTheme();
  const { questions: qs } = props;
  return (
    <View testID="top-questions" onLayout={props.onLayout}>
      {qs.top.cards.map((a) => {
        const { id } = a.q;
        const answered = a.state === "answered" || a.state === "skipped" ? props.answered.find((c) => c.question.id === id) : undefined;
        return answered ? (
          <AnsweredCard
            key={id}
            card={answered}
            agent={answered.reply.to?.agent ?? props.agent}
            posts={props.posts}
            onDone={props.onDone}
            onAgain={() => qs.act(id, "again")}
          />
        ) : (
          <AskedCard key={id} card={qs.card(a)} onAct={(act, choice) => qs.act(id, act, choice)} />
        );
      })}
      {qs.top.folded ? (
        <Text testID="answered-fold" accessibilityRole="button" onPress={props.onList} style={[styles.fold, { color: colors.text2 }]}>
          {qs.top.folded} · Show
        </Text>
      ) : null}
    </View>
  );
}

const styles = StyleSheet.create({ fold: { fontFamily: MONO, fontSize: 14, padding: 16 } });
