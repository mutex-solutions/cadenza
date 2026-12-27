/** Keep the writer's exact words, including Markdown. Only ranges found by the server can open a card. */
import type { ReactNode } from "react";
import { answerParts } from "@cadenza/app-state";
import type { PostView, ReplyView } from "@cadenza/app-transport/api";

export function replyWords(reply: ReplyView, field: "text" | "note" | "agent_reply", shown = reply[field]) {
  if (!shown || !reply.mentions?.length) return shown;
  // At a pin, the heading has already been shown separately.
  const offset = (reply[field]?.length ?? 0) - shown.length;
  const parts: ReactNode[] = [];
  let at = 0;
  for (const range of reply.mentions) {
    if (range.field !== field) continue;
    const start = range.start - offset;
    const end = range.end - offset;
    if (start < at || end <= start || end > shown.length || shown[start] !== "@") continue;
    const name = shown.slice(start, end);
    parts.push(
      shown.slice(at, start),
      <span className="cz-reply-mention" key={`${field}-${start}-${name}`}>
        {name}
      </span>,
    );
    at = end;
  }
  return [...parts, shown.slice(at)];
}

export function answerWithNames(reply: ReplyView, posts: PostView[], by: string) {
  return answerParts(reply, posts, by).map((part) => (typeof part === "string" ? part : replyWords(reply, part.field)));
}
