/** A reply the owner already sent, the agent's answer to it, and whether the agent picked it up. */
import { View } from "react-native";
import { Text } from "../../../ui/Text";
import type { ReplyView } from "@cadenza/app-transport/api";
import { htmlToText } from "../../../lib/text";
import type { Colors } from "../../../theme";
import { replyStyles as styles } from "./replyStyles";
import { replyLabel } from "./replyText";

export function SentReply({ reply: r, colors }: { reply: ReplyView; colors: Colors }) {
  return (
    <View style={[styles.card, { borderColor: colors.line }]}>
      <Text style={{ color: colors.text, fontWeight: "600" }}>{replyLabel(r)}</Text>
      {r.question_text ? <Text style={{ color: colors.muted }}>{htmlToText(r.question_text)}</Text> : null}
      {r.text ? <Text style={{ color: colors.text, marginTop: 4 }}>{r.text}</Text> : null}
      {r.files?.length ? <Text style={{ color: colors.muted }}>{r.files.length} photo(s)</Text> : null}
      {r.agent_reply ? <Text style={{ color: colors.good, marginTop: 6 }}>Agent: {r.agent_reply}</Text> : null}
      <Text style={{ color: colors.muted, fontSize: 12, marginTop: 4 }}>
        {r.delivered ? "Delivered to the agent" : "Not picked up yet"}
      </Text>
    </View>
  );
}
