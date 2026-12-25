/** A reply the owner already sent, the agent's answer to it, and whether the agent picked it up. */
import { Pressable, View } from "react-native";
import { Text } from "../../../ui/Text";
import { useTitleFocus } from "../../../ui/useTitleFocus";
import { answerSummary, answerWords, describeSpot, notPickedUp, placeOfSpot, type PagePlace } from "@cadenza/app-state";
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
  /** Its pin was tapped: it stands out, and a screen reader starts on it. */
  opened?: boolean;
  /** Shows the page and part it is pinned to, on a version with pages. */
  onShow?: (place: PagePlace) => void;
  colors: Colors;
}) {
  const { reply: r, colors } = props;
  const { onShow } = props;
  const title = useTitleFocus(props.opened ? r.id : "");
  const place = r.spot && placeOfSpot(r.spot, props.post);
  const where = r.spot ? (
    <Text style={{ color: place && onShow ? colors.accentInk : colors.muted }}>On {describeSpot(r.spot, props.post)}</Text>
  ) : null;
  // An answer says it all in one line; anything else has its words below.
  const answer = r.kind === "answer";
  const picked = r.delivered ? "Delivered to the agent" : notPickedUp(r);
  return (
    <View testID="sent-reply" style={[styles.card, { borderColor: props.opened ? colors.accent : colors.line }]}>
      <Text ref={title} style={{ color: colors.text, fontWeight: "600" }}>
        {answer ? answerSummary(r, props.post ? [props.post] : []) : replyLabel(r)}
      </Text>
      {place && onShow ? (
        <Pressable
          accessibilityRole="button"
          accessibilityHint="Shows it"
          onPress={() => onShow(place)}
          style={{ minHeight: 44, justifyContent: "center" }}
        >
          {where}
        </Pressable>
      ) : (
        where
      )}
      {r.key ? <Text style={{ color: colors.muted }}>{r.key}</Text> : null}
      {r.question_text ? <Text style={{ color: colors.muted }}>{htmlToText(r.question_text)}</Text> : null}
      {r.text && !answer ? <Text style={{ color: colors.text, marginTop: 4 }}>{r.text}</Text> : null}
      {r.files?.length && !answer ? (
        <Text style={{ color: colors.muted }}>{r.files.length === 1 ? "1 photo" : `${r.files.length} photos`}</Text>
      ) : null}
      {r.agent_reply ? <Text style={{ color: colors.good, marginTop: 6 }}>Agent: {r.agent_reply}</Text> : null}
      <Text style={{ color: colors.muted, fontSize: 12, marginTop: 4 }}>
        {[r.correction ? answerWords.correction : "", picked, props.corrected ? answerWords.corrected : ""].filter(Boolean).join(" · ")}
      </Text>
    </View>
  );
}
