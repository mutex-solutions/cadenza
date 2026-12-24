/** A reply the owner already sent, the agent's answer to it, and whether the agent picked it up. */
import { View } from "react-native";
import { Text } from "../../../ui/Text";
import { answerWords, describeSpot, notPickedUp } from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import type { Colors } from "../../../theme";
import { replyStyles as styles } from "./replyStyles";
import { replyLabel } from "./replyText";

export function SentReply(props: {
  reply: ReplyView;
  /** The version it is on: its parts have names. */
  post?: PostView;
  /** A later answer to the same question took its place. */
  corrected?: boolean;
  colors: Colors;
}) {
  const { reply: r, colors } = props;
  const picked = r.delivered ? "Delivered to the agent" : notPickedUp(r);
  return (
    <View style={[styles.card, { borderColor: colors.line }]}>
      <Text style={{ color: colors.text, fontWeight: "600" }}>{replyLabel(r)}</Text>
      {r.spot ? <Text style={{ color: colors.muted }}>On {describeSpot(r.spot, props.post)}</Text> : null}
      {r.question_text ? <Text style={{ color: colors.muted }}>{htmlToText(r.question_text)}</Text> : null}
      {r.text ? <Text style={{ color: colors.text, marginTop: 4 }}>{r.text}</Text> : null}
      {r.files?.length ? (
        <Text style={{ color: colors.muted }}>{r.files.length === 1 ? "1 photo" : `${r.files.length} photos`}</Text>
      ) : null}
      {r.agent_reply ? <Text style={{ color: colors.good, marginTop: 6 }}>Agent: {r.agent_reply}</Text> : null}
      <Text style={{ color: colors.muted, fontSize: 12, marginTop: 4 }}>
        {[r.correction ? answerWords.correction : "", picked, props.corrected ? answerWords.corrected : ""].filter(Boolean).join(" · ")}
      </Text>
    </View>
  );
}
