/** A reply that was sent, by whom, the agent's answer to it, and whether the agent picked it up. */
import { useContext } from "react";
import { Pressable, View } from "react-native";
import { Text } from "../../../ui/Text";
import { useTitleFocus } from "../../../ui/useTitleFocus";
import {
  answerSummary,
  answerWords,
  attachArtifactWords,
  commentState,
  madeByPerson,
  wordsListed,
  countFiles,
  isAnothers,
  describeSpot,
  placeOfSpot,
  spotOnPart,
  type CommentPlace,
  type PagePlace,
} from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import { MONO, type Colors } from "../../../theme";
import { SentFiles } from "../member/SentFiles";
import { useLitText } from "../../sharing/useLitText";
import { WritersContext } from "../writers";
import { replyStyles as styles } from "./replyStyles";
import { replyLabel } from "./replyText";

export function SentReply(props: {
  reply: ReplyView;
  received?: boolean;
  /** The version it is on: its parts have names. */
  post?: PostView;
  /** The later answer to the same question that took its place. */
  corrected?: ReplyView;
  /** Shown among the comments on this place, in its sheet: neither its kind nor the place is said again. */
  listed?: CommentPlace;
  /** Its pin was tapped: it stands out, and a screen reader starts on it. */
  opened?: boolean;
  /** Shows the page and part it is pinned to, on a version with pages. */
  onShow?: (place: PagePlace) => void;
  colors: Colors;
}) {
  const { reply: r, colors, listed } = props;
  const { onShow } = props;
  const { who, owner, yours } = useContext(WritersContext);
  const by = who(r);
  const light = useLitText();
  // Your own words say so only where others write too.
  const named = !!owner || isAnothers(by);
  const title = useTitleFocus(props.opened ? r.id : "");
  const place = r.spot && placeOfSpot(r.spot, props.post);
  const exact = listed && r.spot ? spotOnPart(r.spot) : "";
  const where = exact ? (
    <Text style={[styles.said, { color: colors.muted }]}>On {exact}</Text>
  ) : r.spot && !listed ? (
    <Text style={[styles.said, { color: place && onShow ? colors.accentInk : colors.muted }]}>On {describeSpot(r.spot, props.post)}</Text>
  ) : null;
  // An answer says it all in one line; anything else has its words below.
  const answer = r.kind === "answer";
  // The files of somebody else's artifact open here; an answer of your own names its files in its line.
  const said = props.received ? { ...r, files: undefined } : r;
  const picked = commentState(r, !!yours && madeByPerson(props.post));
  return (
    <View testID="sent-reply" style={[styles.card, { borderColor: props.opened ? colors.accent : colors.line }]}>
      {!listed || named || r.kind === "verdict" ? (
        <Text ref={title} style={[styles.said, { color: colors.text, fontWeight: "600" }]}>
          {answer
            ? light(answerSummary(said, props.post ? [props.post] : [], by), said)
            : [named ? by : "", listed && r.kind !== "verdict" ? "" : replyLabel(r)].filter(Boolean).join(" · ")}
        </Text>
      ) : null}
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
      {r.key ? <Text style={[styles.said, { color: colors.muted }]}>{r.key}</Text> : null}
      {r.question_text ? <Text style={[styles.said, { color: colors.muted }]}>{htmlToText(r.question_text)}</Text> : null}
      {r.text && !answer ? (
        <Text style={[styles.said, { color: colors.text, marginTop: listed ? 0 : 4 }]}>
          {light(listed ? wordsListed(r, listed) : r.text)}
        </Text>
      ) : null}
      {r.artifacts?.length && !answer ? (
        <Text style={[styles.said, { color: colors.muted }]}>{attachArtifactWords.count(r.artifacts.length)}</Text>
      ) : null}
      {props.received ? <SentFiles files={r.files} /> : null}
      {r.files?.length && !answer && !props.received ? (
        <Text style={[styles.said, { color: colors.muted }]}>{countFiles(r.files.length)}</Text>
      ) : null}
      {r.agent_reply ? <Text style={[styles.said, { color: colors.good, marginTop: 6 }]}>Agent: {light(r.agent_reply)}</Text> : null}
      <Text style={{ color: colors.muted, fontFamily: MONO, fontSize: 12, marginTop: 4 }}>
        {[r.correction ? answerWords.correction : "", picked, props.corrected ? answerWords.correctedBy(who(props.corrected)) : ""]
          .filter(Boolean)
          .join(" · ")}
      </Text>
    </View>
  );
}
