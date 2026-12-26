import { useContext, useState, type ComponentProps } from "react";
import { StyleSheet, View } from "react-native";
import { artifactCards, questionWords } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { LinkButton } from "../../../ui/LinkButton";
import { AccessCards } from "../AccessCards";
import { RequestCards } from "../RequestCards";
import { UnsentCard } from "../UnsentCard";
import { useUnsent } from "../useWords";
import { WritersContext } from "../writers";
import { ReadCard } from "./ReadCard";

/**
 * The cards above a version of somebody else's artifact. Who can edit answers what is open as on their own, and reads
 * what is answered: the answer may be another person's. A long group folds into a single line.
 */
export function MemberCards(props: ComponentProps<typeof RequestCards> & { whole: ThreadView; edits: boolean }) {
  const { whole, edits, ...rest } = props;
  const [all, setAll] = useState(false);
  const { owner } = useContext(WritersContext);
  const unsent = useUnsent(edits ? undefined : whole, props.postId, owner, true);
  const cards = artifactCards(whole, props.postId);
  const open = edits ? [] : [...cards.reviews, ...cards.questions];
  const items = [
    ...open.map((q) => ({ q, reply: undefined })),
    ...cards.answered.filter((c) => !edits || !c.reply.author?.you).map((c) => ({ q: c.question, reply: c.reply })),
  ];
  const toggle = questionWords.toggleGroup(items.length, all);
  return (
    <>
      {edits ? <RequestCards {...rest} whole={whole} received /> : <AccessCards received req={rest.requests} above={0} />}
      {unsent.map((u) => (
        <UnsentCard key={u.key} unsent={u} />
      ))}
      {toggle ? (
        <View style={styles.more}>
          <LinkButton testID="read-more" label={toggle} onPress={() => setAll(!all)} />
        </View>
      ) : null}
      {(!toggle || all) && items.map(({ q, reply }) => <ReadCard key={q.id} q={q} reply={reply} posts={whole.posts} />)}
    </>
  );
}

const styles = StyleSheet.create({ more: { paddingHorizontal: 16, paddingTop: 8 } });
