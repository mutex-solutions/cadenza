// What a person wrote on an artifact and hasn't sent: which version and question the words belong to, sending them,
// and which of them can't be sent any more. Each app keeps the words its own way.
import { PlainError } from "@cadenza/app-transport";
import type { PostView, QuestionView, ReplyView, Spot, ThreadView } from "@cadenza/app-transport/api";
import { keptArtifacts } from "./attachArtifacts.ts";
import { fileIds, hasFilesOf, keptFiles } from "./keptFiles.ts";
import { isAnothers, mayChange, writersOf } from "./authors.ts";
import type { NoteOwner } from "./memberNote.ts";
import { newId } from "./newId.ts";
import { answerWords, decisionNames } from "./wording.ts";
import { changesText, postParts, spotPart } from "./spots.ts";

/**
 * The words of one answer or comment. Only the fields someone filled in; sending is set while they are on their way,
 * why is the reason for a change to a proposal,
 * failed when a send went wrong, to the session picked when the agent that asked can't get it, queued when they wait for Send all. list, body, send_id and post hold comments and a send whose outcome isn't known;
 * a comment's own words hold body and send_id of its last try. files are the attached ones (keptFiles.ts),
 * artifacts the attached notes and uploads (attachArtifacts.ts).
 */
export type Words = Readonly<
  Partial<
    Record<
      | "choice"
      | "note"
      | "why"
      | "text"
      | "part"
      | "sending"
      | "failed"
      | "decision"
      | "queued"
      | "list"
      | "body"
      | "send_id"
      | "post"
      | "to"
      | "files"
      | "artifacts",
      string | null
    >
  >
>;

/** Where the words for a question or a version are kept. Ids never repeat, so another question can't show them. */
export const wordsKey = {
  answer: (questionId: string) => questionId,
  changes: (questionId: string) => `${questionId}.changes`,
  /** A correction of an answer the agent has. */
  again: (questionId: string) => `${questionId}.again`,
  comment: (postId: string) => `${postId}.comment`,
  /** The comments collected on a version. */
  comments: (postId: string) => `${postId}.comments`,
  /** A comment that waits, half changed. */
  edit: (commentId: string) => `${commentId}.edit`,
  /** The comments begun on parts of a version, neither sent nor collected. */
  spots: (postId: string) => `${postId}.spots`,
  /** One of those, for a store that knows them by part (onSpots). */
  spot: (postId: string, spot: Spot) => `${postId}.spots/${spotPart(spot)}`,
  /** A send of an artifact's queue until its outcome is known. */
  send: (artifactId: string) => `${artifactId}.send`,
};

/** Whether there is anything to lose. */
export function written(w: Words): boolean {
  return !!(w.choice || w.decision || w.note?.trim() || w.why?.trim() || w.text?.trim() || w.files || w.artifacts);
}

/** The same, also for a list of comments. */
export function holdsWords(w: Words): boolean {
  return written(w) || !!w.list;
}

/** What a send says, with the id it goes under. */
export type Once = <B extends object>(body: B) => B & { send_id: string };

/**
 * The id a comment goes under: the one of the last try when it says the same, because that one may have arrived and
 * the server stores an id once. Anything else is a new comment.
 */
export function tryOf(last: Words, body: object): { send_id: string; body: string } {
  const said = JSON.stringify(body);
  return { send_id: (last.body === said && last.send_id) || `s_${newId()}`, body: said };
}

/** The last try alone, for words that are edited: they may be changed back. */
export function lastTry({ send_id, body }: Words): Words {
  return send_id && body ? { send_id, body } : {};
}

/** The comment arrived and was taken back since: pressing Send again is to send a new one. */
export class TakenBackError extends PlainError {
  constructor() {
    super(answerWords.takenBack);
  }
}

/** What the server says it stored; fails when that was taken back since. */
export function stillThere<T extends { taken_back?: boolean }>(out: T): T {
  if (out.taken_back) throw new TakenBackError();
  return out;
}

/** The words as they are for a new comment, without the last try. */
function untried(w: Words): Words {
  return { ...w, send_id: undefined, body: undefined, failed: undefined };
}

/**
 * Sends words. They stay kept until the server has them, and when it refuses. A comment is sent through once, which
 * keeps its id with the words before it leaves. What can fail before that, such as uploading its photos, goes first:
 * words that failed here without an id are taken for those of an older app, which may have arrived.
 */
export async function sendWords<T>(keep: (words: Words) => void, words: Words, send: (once: Once) => Promise<T>): Promise<T> {
  let now = words;
  keep({ ...now, sending: "1" });
  try {
    const out = await send((body) => {
      const tried = tryOf(now, body);
      now = { ...now, ...tried };
      keep({ ...now, sending: "1" });
      return { ...body, send_id: tried.send_id };
    });
    keep({});
    return out;
  } catch (e) {
    if (e instanceof TakenBackError) keep(untried(now));
    else keep(written(now) ? { ...now, failed: "1" } : now);
    throw e;
  }
}

/** Compare draft contents without counting upload progress or send status as edits. */
export const saidIn = (w: Words): string =>
  JSON.stringify([w.choice, w.note, w.why, w.text, w.part, w.decision, fileIds(w), w.artifacts].map((v) => v || ""));

/** Whether two sets of words say the same, however far they got. */
export const sameWords = (a: Words, b: Words): boolean => saidIn(a) === saidIn(b);

/**
 * How sendWords keeps the words it sends: once they are on their way, only those are cleared or marked as failed. What
 * was written meanwhile stays, for a new comment once the first has arrived, and words forgotten at sign-out don't come
 * back.
 */
export function keepWhileSending(read: () => Words, keep: (words: Words) => void, sent: Words): (words: Words) => void {
  let begun = false;
  return (words) => {
    const now = read();
    if (!begun || sameWords(now, sent)) keep(words);
    else if (!Object.keys(words).length && now.send_id) keep(untried(now));
    begun = true;
  };
}

/** Whether comments on this version wait here: collected, or begun and not sent. */
export function commentsWait(postId: string, read: (key: string) => Words): boolean {
  return [wordsKey.comment(postId), wordsKey.comments(postId), wordsKey.spots(postId)].some((key) => holdsWords(read(key)));
}

const mine = (r: ReplyView, owner?: NoteOwner) => (r.author ? !!r.author.you : !owner);

/** Whether something is written on this version: a version that arrives now must not take its place on screen. */
export function writingOn(view: ThreadView, postId: string, read: (key: string) => Words, owner?: NoteOwner): boolean {
  if (commentsWait(postId, read)) return true;
  // Words left at a question you skipped wait for Answer after all; they hold nothing.
  const skipped = new Set(view.replies.filter((r) => r.skipped && mine(r, owner)).map((r) => r.question));
  return view.questions.some(
    (q) =>
      q.post_id === postId &&
      [...(skipped.has(q.id) ? [] : [wordsKey.answer(q.id)]), wordsKey.changes(q.id), wordsKey.again(q.id)].some((k) => written(read(k))),
  );
}

/** Words that can't be sent any more. */
export interface Unsent {
  key: string;
  /** None for a comment. */
  question?: QuestionView;
  text: string;
  why: string;
}

/** Words as text to copy, with the name of the part they are about. */
export function textOf(w: Words, post?: PostView): string {
  const part = postParts(post).find((p) => p.key === w.part)?.label;
  const decision = w.decision && decisionNames[w.decision as keyof typeof decisionNames];
  const files = keptFiles(w.files).map((f) => f.name);
  const artifacts = keptArtifacts(w).map((a) => a.title || "Untitled");
  const text = [
    w.choice,
    decision,
    w.note?.trim(),
    w.why?.trim(),
    w.text?.trim(),
    files.length && `Files: ${files.join(", ")}`,
    artifacts.length && `Artifacts: ${artifacts.join(", ")}`,
  ]
    .filter(Boolean)
    .join("\n");
  return part ? `${part}: ${text}` : text;
}

function storedText(text?: string | null): string {
  // Replies expose the original Markdown; only trim and reconcile platform line endings.
  return (text ?? "").replace(/\r\n?/g, "\n").trim();
}

function sameArtifacts(w: Words, reply: ReplyView): boolean {
  const sent = reply.artifacts ?? [];
  const kept = keptArtifacts(w);
  return sent.length === kept.length && kept.every(({ id }) => sent.includes(id));
}

function matchesAnswer(w: Words, reply: ReplyView, post: PostView | undefined): boolean {
  if (reply.skipped || !hasFilesOf(w, reply) || !sameArtifacts(w, reply)) return false;
  if (!reply.verdict) {
    // The words with an approval or a rejection come back as its note; only a change has a new wording and a note.
    const said = reply.decision && reply.decision !== "change" ? reply.note || reply.text : reply.text;
    return (
      (w.choice ?? "") === (reply.choice ?? "") &&
      (w.decision ?? "") === (reply.decision ?? "") &&
      storedText(w.note) === storedText(said) &&
      (reply.decision !== "change" || storedText(w.why) === storedText(reply.note))
    );
  }
  if (reply.verdict !== "request_changes") return false;
  const text = storedText(w.text);
  if (!w.part) return !reply.spot && text === storedText(reply.text);
  const part = postParts(post).find((p) => p.key === w.part);
  if (!part) return false;
  const spot = reply.spot;
  if (!spot) return storedText(changesText(text, part)) === storedText(reply.text);
  return (
    spot.attachment === part.spot.attachment &&
    spot.block === part.spot.block &&
    Object.keys(spot).every((key) => key === "attachment" || key === "block") &&
    text === storedText(reply.text)
  );
}

/** A kept correction already stored by the server, rather than one still being written. */
export function correctionArrived(words: Words, reply: ReplyView, post?: PostView, editable = reply.delivered): boolean {
  // An editable correction can repeat what the agent already has before Send is pressed.
  return !!reply.correction && (!editable || !!words.failed) && matchesAnswer(words, reply, post);
}

/**
 * Words that can't be sent from this version, and the keys the app can clear because the server has them. owner is given
 * on somebody else's artifact.
 */
export function unsentWords(
  view: ThreadView,
  read: (key: string) => Words,
  postId?: string,
  owner?: NoteOwner,
  viewsOnly = false,
): { unsent: Unsent[]; arrived: string[] } {
  const latest = [...view.posts].sort((a, b) => b.seq - a.seq)[0]?.id;
  const first = new Map<string, ReplyView>();
  const last = new Map<string, ReplyView>();
  // Thread replies are oldest first. A correction never proves that a first answer arrived, or vice versa.
  for (const reply of view.replies) {
    if (reply.kind !== "answer" || !reply.question) continue;
    if (!first.has(reply.question)) first.set(reply.question, reply);
    last.set(reply.question, reply);
  }
  const who = writersOf(view, owner);
  const unsent: Unsent[] = [];
  const arrived: string[] = [];
  for (const q of view.questions) {
    const visible = !postId || (q.post_id || latest) === postId;
    const reply = last.get(q.id);
    if (!visible && !reply) continue;
    const about = reply?.post || q.post_id || latest;
    const old = !!q.review && about !== latest;
    const stored = q.status === "answered" ? reply : undefined;
    const initial = stored && first.get(q.id);
    const again = wordsKey.again(q.id);
    // The first answer counts, and only its owner or who gave it corrects it.
    const sendable = !viewsOnly && !!stored?.delivered && !old && mayChange(stored, owner);
    const by = who(initial);
    // Words the agent already has only stay a draft while a correction can still be written.
    const editable = sendable && !stored?.session_ended;
    const add = (key: string, why: string | undefined, candidate?: ReplyView) => {
      const w = read(key);
      if (w.sending || !written(w)) return;
      if (candidate && !mine(candidate, owner)) candidate = undefined;
      // Skip leaves your words on the device for Answer after all.
      if (candidate?.skipped && key === wordsKey.answer(q.id)) return;
      const post = view.posts.find((p) => p.id === (candidate?.post || about));
      if (candidate && (key === again ? correctionArrived(w, candidate, post, editable) : matchesAnswer(w, candidate, post)))
        arrived.push(key);
      else if (visible && why) unsent.push({ key, question: q, text: textOf(w, post), why });
    };
    const answeredBefore =
      initial && isAnothers(by)
        ? initial.skipped
          ? answerWords.unsent.skippedBy(by)
          : answerWords.unsent.answeredBy(by)
        : answerWords.unsent.answered;
    const gone = viewsOnly
      ? answerWords.unsent.viewsOnly
      : old
        ? answerWords.unsent.newVersion
        : q.status === "open"
          ? undefined
          : q.status === "answered"
            ? answeredBefore
            : q.status === "withdrawn"
              ? answerWords.unsent.withdrawn
              : answerWords.unsent.closed;
    add(wordsKey.answer(q.id), gone, initial);
    add(wordsKey.changes(q.id), gone, initial);
    // A correction can go once the agent has the answer before it, while its session is there.
    // An older matching correction doesn't prove a new attempt to restore those words arrived.
    const late = stored?.session_ended ? answerWords.unsent.ended : undefined;
    add(again, sendable ? late : (gone ?? answeredBefore), stored);
  }
  // Only after a failed send: the same comment can be meant twice. A comment sent under an id is told by nothing else:
  // the same words may be there from before. One an older app sent is told by its words.
  for (const { id } of view.posts) {
    const w = read(wordsKey.comment(id));
    const isThis = (r: ReplyView) =>
      mine(r, owner) &&
      sameArtifacts(w, r) &&
      (w.send_id ? r.send_id === w.send_id : !r.send_id && r.kind === "note" && r.post === id && storedText(r.text) === storedText(w.text));
    if (w.failed && !w.sending && written(w) && view.replies.some(isThis)) arrived.push(wordsKey.comment(id));
  }
  return { unsent, arrived };
}
