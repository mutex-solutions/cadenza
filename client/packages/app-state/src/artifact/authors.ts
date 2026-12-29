// Who wrote what on an artifact several people write in, on the web and the phone. What its owner wrote carries no
// author; a server before 0.3.10 names none.
import type { Author, ThreadView } from "@cadenza/app-transport/api";
import { tellApart } from "../names/tellApart.ts";

/** Whose artifact it is, when it is somebody else's. */
type Named = Pick<Author, "handle" | "name">;

/** Something somebody wrote: a reply or a version. */
interface Written {
  author?: Author;
}

/** The name of who wrote something, as the first word of a sentence: "You" or "Mai"; "" while that isn't certain. */
export type Who = (item?: Written) => string;

const YOU = "You";

/** Stands for the owner while it isn't certain whose the artifact is: what carries no author is nobody's by name. */
export const unknownOwner: Named = { handle: "", name: "" };

/** On your own artifact with nobody in it. */
export const onlyYou: Who = () => YOU;

/**
 * Names who wrote each reply and version of an artifact. owner is given on somebody else's; on your own, what has no
 * author is yours. The @handle stands beside a name that could be taken for another's (tellApart).
 */
export function writersOf(view: Pick<ThreadView, "posts" | "replies">, owner?: Named): Who {
  const names = tellApart();
  if (owner && owner !== unknownOwner) names.count(owner, "");
  // An agent and the person who sent it have the same account but different displayed names.
  for (const { author } of [...view.posts, ...view.replies])
    if (author && !author.you) names.count(author, author.id || author.handle || author.name);
  return (item) => {
    const author = item?.author;
    if (author) return author.you ? YOU : names.say(author);
    if (owner === unknownOwner) return "";
    return owner ? names.say(owner) : YOU;
  };
}

/** Whether you may take a reply back or correct it: the owner anybody's, everybody else only their own. */
export function mayChange(reply: Written, owner?: Named): boolean {
  return !owner || !!reply.author?.you;
}

/** Whether what you may change is somebody else's: then it isn't called your answer. */
export const isAnothers = (who: string): boolean => who !== YOU;

/**
 * Under an open question, when others can answer it too: "You or Mai can answer. The first answer counts." count is how
 * many others there are, when not all of them are known by name.
 */
export function answerersLine(others: readonly Named[], count = others.length): string {
  if (!count) return "";
  const apart = tellApart();
  for (const p of others) apart.count(p, p.handle);
  const names = [YOU, ...others.map(apart.say)];
  const who = count > 2 || count !== others.length ? `${YOU} or ${count} others` : names.join(", ").replace(/, ([^,]*)$/, " or $1");
  return `${who} can answer. The first answer counts.`;
}
