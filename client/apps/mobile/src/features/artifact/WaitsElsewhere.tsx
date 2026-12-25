/** Questions and reviews on a version that isn't shown: one line each, which opens that version. */
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import { StyleSheet } from "react-native";
import { MONO, useTheme } from "../../theme";
import { Text } from "../../ui/Text";

export function WaitsElsewhere(props: {
  questions: QuestionView[];
  posts: PostView[];
  tabs: { value: string; label: string }[];
  onShow: (postId: string) => void;
}) {
  const { colors } = useTheme();
  return props.questions.map((q) => {
    const p = props.posts.find((x) => x.id === q.post_id);
    return (
      <Text
        key={q.id}
        accessibilityRole="button"
        onPress={p ? () => props.onShow(p.id) : undefined}
        style={[styles.line, { color: colors.text2 }]}
      >
        {q.review ? "A review" : "A question"} waits on{" "}
        {p ? (props.tabs.find((x) => x.value === p.id)?.label ?? "another version") : "another version"}
        {p ? " · Show it" : ""}
      </Text>
    );
  });
}

const styles = StyleSheet.create({ line: { fontFamily: MONO, fontSize: 14, padding: 16 } });
