import { noAnswerText, type StarEnd } from "@cadenza/app-state";
import { S } from "@cadenza/strings";

/** What to say when a star ended; nothing when a later tap replaced it, which says its own. */
export function starSaid(on: boolean, end: StarEnd): string | undefined {
  if (end === "replaced") return undefined;
  if (end === "taken") return on ? S.toast.starred : S.toast.unstarred;
  return noAnswerText(end.failed) ?? S.toast.starFailed;
}
