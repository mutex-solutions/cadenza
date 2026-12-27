/** Native replies and answer cards use the same names as the post above them. */
import { useContext } from "react";
import { mentionPattern, mentionProse } from "@cadenza/app-state";
import type { ReplyView } from "@cadenza/app-transport/api";
import { useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { LitContext } from "./useMentions";

export function useLitText() {
  const lit = useContext(LitContext);
  const { colors } = useTheme();
  return function light(text: string, answer?: ReplyView) {
    if (!lit || !text.includes("@")) return text;
    const parts = [];
    let from = 0;
    // Do not light the author, file names or a choice supplied by the agent. The summary quotes each written part.
    let written = answer ? "·".repeat(text.length) : mentionProse(text);
    if (answer) {
      // Separate the quoted parts without adding Markdown indentation before the first word.
      let from = 0;
      for (const part of [answer.text, answer.note]) {
        if (!part) continue;
        const at = text.indexOf(`“${part}”`, from);
        if (at < 0) continue;
        from = at + 1 + part.length;
        written = written.slice(0, at) + ` ${mentionProse(part)} ` + written.slice(from + 1);
      }
    }
    for (const m of written.matchAll(new RegExp(mentionPattern, "gu"))) {
      const handle = m[1];
      if (!handle || !Object.hasOwn(lit.names, handle)) continue;
      const start = m.index + m[0].indexOf("@");
      parts.push(
        text.slice(from, start),
        <Text
          key={start}
          accessibilityRole="button"
          style={{
            color: colors.accentInk,
            textDecorationLine: "underline",
            textDecorationStyle: lit.names[handle] === "invited" ? "dotted" : "solid",
          }}
          onPress={() => lit.open(handle)}
        >{`@${handle}`}</Text>,
      );
      from = start + handle.length + 1;
    }
    return from ? [...parts, text.slice(from)] : text;
  };
}
