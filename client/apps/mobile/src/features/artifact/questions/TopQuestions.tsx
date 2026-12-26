import type { ReactNode } from "react";
import { StyleSheet, View, type LayoutChangeEvent } from "react-native";
import type { AnsweredCard as Answered } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { MONO, useTheme } from "../../../theme";
import { Text } from "../../../ui/Text";
import { useOpeningTap } from "../../../ui/useOpeningTap";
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
        const card = answered ? (
          <AnsweredCard
            card={answered}
            agent={answered.reply.to?.agent ?? props.agent}
            posts={props.posts}
            onDone={props.onDone}
            onAgain={() => qs.act(id, "again")}
          />
        ) : (
          <AskedCard card={qs.card(a)} onAct={(act, choice) => qs.act(id, act, choice)} />
        );
        return (
          <OneCard key={id} state={a.state}>
            {card}
          </OneCard>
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

/** Where a question's card is. Answer after all comes where Skip was: the second tap of a double tap doesn't press it. */
function OneCard(props: { state: string; children: ReactNode }) {
  return <View {...useOpeningTap(props.state)}>{props.children}</View>;
}

const styles = StyleSheet.create({ fold: { fontFamily: MONO, fontSize: 14, padding: 16 } });
