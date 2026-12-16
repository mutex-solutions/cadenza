/** Plain-words labels for the reply panel: what kind of reply was sent. */
import { S } from "@cadenza/strings";
import type { ReplyView } from "@cadenza/app-transport/api";

/** The heading of a reply already sent. */
export function replyLabel(r: ReplyView): string {
  switch (r.kind) {
    case "answer":
      if (r.verdict === "approve") return "Approved";
      if (r.verdict === "request_changes") return S.artifact.askedForChanges;
      return r.choice ? `Answer: ${r.choice}` : "Answer";
    case "verdict":
      return r.verdict === "approve" ? "Approved" : S.artifact.askedForChanges;
    case "comment":
      return "Pinned comment";
    case "sketch":
      return "Sketch";
    default:
      return "Note";
  }
}
