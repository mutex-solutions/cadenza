// The answers and comments that wait until you press Send all. They are the words an app keeps for a question anyway,
// marked as queued, so they live, survive and go exactly like a half-written answer.
import { PlainError } from "@cadenza/app-transport";
import type { FileRef, PostView, QuestionView, Spot, ThreadView } from "@cadenza/app-transport/api";
import { placeName, saidOn, type CommentPlace } from "../artifact/commenting.ts";
import { describeSpot, postParts, spotPart } from "../artifact/spots.ts";
import { artifactsText, attachArtifactWords, keptArtifacts } from "../artifact/attachArtifacts.ts";
import { countFiles, fileSaid, filesText, keptFiles, refsOf, type KeptFile, type QueuedFile } from "../artifact/keptFiles.ts";
import { newId } from "../artifact/newId.ts";
import { textOf, tryOf, unsentWords, wordsKey, written, type Unsent, type Words } from "../artifact/unsent.ts";
import { answerWords, decisionNames } from "../artifact/wording.ts";
import type { Asked } from "./order.ts";

/** Where an app keeps words on the device. */
export interface WordsStore {
  read(key: string): Words;
  /** Words without anything in them go. */
  keep(key: string, words: Words, spot?: Spot): void;
  /** Resolves once what was kept is on the device, and fails when it isn't. For a store that writes behind. */
  saved?(): Promise<void>;
}

/** What you say to a proposal. "change" needs the new wording. */
export type ProposalDecision = "approve" | "change" | "reject";

export interface AnswerBody {
  choice?: string;
  /** For a change: the new wording. */
  text?: string;
  /** What you say with a decision on a proposal. */
  note?: string;
  decision?: ProposalDecision;
  files?: FileRef[];
}

function decisionOf(w: Words): ProposalDecision | undefined {
  return w.decision === "approve" || w.decision === "change" || w.decision === "reject" ? w.decision : undefined;
}

/** What is sent for these words; only a proposal takes a decision. */
export function bodyOf(words: Words, proposal: boolean): AnswerBody {
  const said = words.note?.trim();
  const decision = proposal ? decisionOf(words) : undefined;
  const text = decision && decision !== "change" ? undefined : said;
  const note = decision === "change" ? words.why?.trim() : decision && said;
  const files = refsOf(words);
  return {
    ...(words.choice ? { choice: words.choice } : {}),
    ...(decision ? { decision } : {}),
    ...(text ? { text } : {}),
    ...(note ? { note } : {}),
    ...(files.length ? { files } : {}),
  };
}

/** What is sent for an answer written like this. */
export function answerBody(q: QuestionView, words: Words): AnswerBody {
  return bodyOf(words, !!q.proposal_html);
}

/** Whether there is enough to send. A proposal needs a decision, and a change its new wording. */
export function canSend(q: QuestionView, words: Words): boolean {
  const { choice, text, decision } = answerBody(q, words);
  if (q.proposal_html) return !!decision && (decision !== "change" || !!text);
  return !!choice || !!text;
}

/** Puts an answer in the queue. */
export function queueAnswer(store: WordsStore, q: QuestionView, words: Words): void {
  if (words.artifacts || store.read(wordsKey.answer(q.id)).artifacts) throw new PlainError(attachArtifactWords.notQueued);
  store.keep(wordsKey.answer(q.id), {
    choice: words.choice,
    note: words.note,
    why: words.why,
    decision: words.decision,
    to: words.to,
    files: words.files,
    queued: "1",
  });
}

/** Takes an answer out of the queue to change it: its words are in the form again. */
export function changeWaiting(store: WordsStore, q: QuestionView): void {
  store.keep(wordsKey.answer(q.id), { ...store.read(wordsKey.answer(q.id)), queued: undefined });
}

/** Takes an answer out of the queue. What you picked goes; words you typed and files you attached stay in the form. */
export function takeOut(store: WordsStore, q: QuestionView): void {
  const { note, why, files } = store.read(wordsKey.answer(q.id));
  store.keep(wordsKey.answer(q.id), { note, why, files });
}

/** An answer that waits, in one line: "Fixed · “until Monday”". */
export function waitingAnswer(q: QuestionView, words: Words): string {
  const { choice, decision, text, note, files } = answerBody(q, words);
  return [choice, decision && decisionNames[decision], text && `“${text}”`, note && `“${note}”`, files && countFiles(files.length)]
    .filter(Boolean)
    .join(" · ");
}

/** The questions "Use recommended for the rest" answers. Never a proposal, and never one you wrote something for. */
export function recommendedRest(asked: readonly Asked[], read: (key: string) => Words): Asked[] {
  return asked.filter(({ q, state }) => {
    if (state !== "open" || q.proposal_html || !q.recommend || !q.choices?.includes(q.recommend)) return false;
    const w = read(wordsKey.answer(q.id));
    return !written(w) && !w.sending;
  });
}

/** Puts the recommended answer in the queue for every question you haven't answered. Returns how many. */
export function queueRecommended(store: WordsStore, asked: readonly Asked[]): number {
  const rest = recommendedRest(asked, (key) => store.read(key));
  for (const { q } of rest) queueAnswer(store, q, { choice: q.recommend });
  return rest.length;
}

/** The proposals one press approves: the open ones you have said nothing about. */
export function openProposals(asked: readonly Asked[], read: (key: string) => Words): Asked[] {
  return asked.filter(({ q, state }) => {
    if (state !== "open" || !q.proposal_html) return false;
    const w = read(wordsKey.answer(q.id));
    return !written(w) && !w.sending;
  });
}

/** Puts Approve in the queue for each of them. Returns their ids, for Undo. */
export function queueApprovals(store: WordsStore, asked: readonly Asked[]): string[] {
  const open = openProposals(asked, (key) => store.read(key));
  for (const { q } of open) queueAnswer(store, q, { ...store.read(wordsKey.answer(q.id)), decision: "approve" });
  return open.map(({ q }) => q.id);
}

/** Which of these approvals Undo can still take out: not the ones that went, or that you changed since. */
export function undoableApprovals(asked: readonly Asked[], ids: readonly string[], read: (key: string) => Words): Asked[] {
  return asked.filter(({ q, state }) => {
    if (state !== "waiting" || !ids.includes(q.id)) return false;
    const w = read(wordsKey.answer(q.id));
    return w.decision === "approve" && !w.note?.trim() && !w.why?.trim() && !w.files && !w.sending;
  });
}

/** Takes these approvals out of the queue again. Who you picked to get the answer stays. */
export function undoApprovals(store: WordsStore, asked: readonly Asked[], ids: readonly string[]): void {
  for (const { q } of undoableApprovals(asked, ids, (key) => store.read(key))) {
    const key = wordsKey.answer(q.id);
    store.keep(key, { to: store.read(key).to });
  }
}

/** A comment you collected on a version, to go with your decision. */
export interface QueuedComment {
  id: string;
  /** A new receipt after a take-back. The local id still holds edits to the comment. */
  sendId?: string;
  text: string;
  /** The part it is about (PostPart.key); none for the whole version. */
  part?: string;
  /** The exact spot, e.g. a line or a point on a picture. It says more than part. */
  spot?: Spot;
  /** The session picked for it, when the agent that made the version can't get it. */
  to?: string;
  /** All of them went up. */
  files?: QueuedFile[];
}

function isComment(v: unknown): v is QueuedComment {
  const c = v as Partial<QueuedComment> | null;
  return (
    typeof c?.id === "string" &&
    (c.sendId === undefined || typeof c.sendId === "string") &&
    typeof c.text === "string" &&
    (c.part === undefined || typeof c.part === "string") &&
    (c.to === undefined || typeof c.to === "string") &&
    (c.spot === undefined || typeof c.spot?.attachment === "number") &&
    (c.files === undefined || Array.isArray(c.files))
  );
}

/** Reads a list of comments kept as text; empty when there is none. */
export function parseComments(text: string | null | undefined): QueuedComment[] {
  try {
    const list: unknown = JSON.parse(text || "[]");
    return Array.isArray(list) ? list.filter(isComment) : [];
  } catch {
    return [];
  }
}

export function commentsOf(read: (key: string) => Words, postId: string | undefined): QueuedComment[] {
  return postId ? parseComments(read(wordsKey.comments(postId)).list) : [];
}

/** Keeps the comments that wait. One that is gone takes its half changed words along: nothing shows them any more. */
export function keepComments(store: WordsStore, postId: string, comments: readonly QueuedComment[]): void {
  const left = new Set(comments.map((c) => c.id));
  for (const { id } of commentsOf((key) => store.read(key), postId))
    if (!left.has(id) && written(store.read(wordsKey.edit(id)))) store.keep(wordsKey.edit(id), {});
  store.keep(wordsKey.comments(postId), { list: comments.length ? JSON.stringify(comments) : undefined });
}

/** Adds a comment to the ones that wait, or changes the one with this id. */
export function keepComment(store: WordsStore, postId: string, comment: Omit<QueuedComment, "id"> & { id?: string }): void {
  const list = commentsOf((key) => store.read(key), postId);
  const id = comment.id ?? newId();
  const next = {
    id,
    text: comment.text.trim(),
    ...(comment.part ? { part: comment.part } : {}),
    ...(comment.spot ? { spot: comment.spot } : {}),
    ...(comment.to ? { to: comment.to } : {}),
    ...(comment.files?.length ? { files: comment.files } : {}),
  };
  const known = list.some((c) => c.id === id);
  keepComments(store, postId, known ? list.map((c) => (c.id === id ? next : c)) : [...list, next]);
}

/** Files that went up, as they are kept with words. */
const keptOf = (files: readonly FileRef[] = []) =>
  files.length ? { files: filesText(files.map(({ sha256: id, name, size, type }) => ({ id, name, size, type }))) } : {};

/** Unfinished comments survive the review that opened them. Collected ones still have Send all on their version. */
function unsentComments(view: ThreadView, read: (key: string) => Words, viewsOnly = false): Unsent[] {
  const latest = view.posts.at(-1)?.id;
  const reviews = new Set(view.questions.filter((q) => q.review).map((q) => q.post_id));
  const why = viewsOnly ? answerWords.unsent.viewsOnly : answerWords.unsent.newVersion;
  return view.posts.flatMap((post) => {
    if (!viewsOnly && (post.id === latest || !reviews.has(post.id))) return [];
    const one = read(wordsKey.comment(post.id));
    const waiting = viewsOnly ? commentsOf(read, post.id).map((c) => textOf({ text: c.text, part: c.part, ...keptOf(c.files) }, post)) : [];
    const texts: [key: string, text: string][] = [
      [wordsKey.comment(post.id), !one.sending && written(one) ? textOf(one, post) : ""],
      ...spotDrafts(read, post.id)
        .filter((d) => !spotArrived(d, view) && !sending.has(d.send_id ?? ""))
        .map((draft): [string, string] => {
          const { id, text, files, artifacts } = draft;
          const words = textOf({ text, artifacts, files: filesText(files ?? []) });
          return [`${wordsKey.spots(post.id)}/${id}`, `${aboutSpot(spotOf(draft), post)}: ${words}`];
        }),
      [wordsKey.comments(post.id), waiting.join("\n\n")],
    ];
    return texts.filter(([, text]) => text).map(([key, text]) => ({ key, text, why }));
  });
}

/** Also show comments from a closed review, even after reopening on the latest version. */
export function leftWords(...[view, read, postId, owner, viewsOnly]: Parameters<typeof unsentWords>): ReturnType<typeof unsentWords> {
  const { unsent, arrived } = unsentWords(view, read, postId, owner, viewsOnly);
  const comments = unsentComments(view, read, viewsOnly);
  return { unsent: [...unsent, ...comments.filter((c) => !arrived.includes(c.key))], arrived };
}

export function dropComment(store: WordsStore, postId: string, id: string): void {
  keepComments(
    store,
    postId,
    commentsOf((key) => store.read(key), postId).filter((c) => c.id !== id),
  );
}

/** A comment begun on a part, with its exact spot (none from before v0.3.15), the id and content of its last try, its files and artifacts (kept as with any words). */
type SpotDraft = Omit<QueuedComment, "files"> & Pick<Words, "send_id" | "body" | "failed" | "artifacts"> & { files?: KeptFile[] };

const spotDrafts = (read: (key: string) => Words, postId: string): SpotDraft[] =>
  parseComments(read(wordsKey.spots(postId)).list) as SpotDraft[];

const keepSpots = (store: WordsStore, postId: string, list: readonly SpotDraft[]) =>
  store.keep(wordsKey.spots(postId), { list: list.length ? JSON.stringify(list) : undefined });

/** The name a part had up to v0.3.7, which didn't tell the pictures of a block apart. */
const oldPart = (part: string) => part.slice(0, part.lastIndexOf(":"));

function draftAt(read: (key: string) => Words, postId: string, part: string): SpotDraft | undefined {
  const list = spotDrafts(read, postId);
  return list.find((c) => c.id === part) ?? list.find((c) => c.id === oldPart(part));
}

const draftOn = (read: (key: string) => Words, postId: string, spot: Spot) => draftAt(read, postId, spotPart(spot));

/** Keeps one, in the place of the one there was. Without words, files or artifacts it goes. */
function putDraft(store: WordsStore, postId: string, draft: SpotDraft): void {
  const others = spotDrafts((key) => store.read(key), postId).filter((c) => c.id !== draft.id && c.id !== oldPart(draft.id));
  keepSpots(store, postId, draft.text.trim() || draft.files?.length || draft.artifacts ? [...others, draft] : others);
}

/** What is attached to one. */
const withIt = ({ files, artifacts }: Pick<SpotDraft, "files" | "artifacts"> = {}) => ({
  ...(files?.length ? { files } : {}),
  ...(artifacts ? { artifacts } : {}),
});

/** The words begun for a comment on this part of a version. */
export function spotDraft(read: (key: string) => Words, postId: string, spot: Spot): string {
  return draftOn(read, postId, spot)?.text ?? "";
}

/** Keeps the words begun for a comment on a part, until it is sent or collected. Without words or files it goes. */
export function keepSpotDraft(store: WordsStore, postId: string, spot: Spot, text: string, tried?: Words): void {
  const read = (key: string) => store.read(key);
  const draft = draftOn(read, postId, spot);
  const { send_id, body } = (text.trim() ? (tried ?? draft) : undefined) ?? {};
  putDraft(store, postId, { id: spotPart(spot), spot, text, send_id, body, ...withIt(draft) });
}

/**
 * The same store, with a key of its own for the words begun on each part (wordsKey.spot). They stay in the version's one
 * list, where everything that counts, clears or holds on to unsent words finds them.
 */
export function onSpots(store: WordsStore): WordsStore {
  const split = (key: string) => /^(.+)\.spots\/(.+)$/.exec(key)?.slice(1) as [postId: string, part: string] | undefined;
  return {
    read: (key) => {
      const at = split(key);
      if (!at) return store.read(key);
      const { text, send_id, body, failed, files, artifacts } = draftAt((k) => store.read(k), ...at) ?? {};
      return {
        ...(text ? { text } : {}),
        ...(files?.length ? { files: filesText(files) } : {}),
        ...(artifacts ? { artifacts } : {}),
        ...(send_id ? { send_id, body } : {}),
        ...(failed ? { failed } : {}),
      };
    },
    keep: (key, words, pointed) => {
      const at = split(key);
      if (!at) return store.keep(key, words);
      const { text, send_id, body, sending, failed, files, artifacts } = words;
      const spot = pointed ?? draftAt((k) => store.read(k), ...at)?.spot;
      putDraft(store, at[0], {
        id: at[1],
        ...(spot ? { spot } : {}),
        text: text ?? "",
        send_id,
        body,
        failed: sending ? "1" : failed,
        ...withIt({ files: keptFiles(files), artifacts }),
      });
    },
  };
}

/**
 * Takes the words begun on one part, and their files, to another, where the person pointed while writing them. A comment
 * that waits there already stays, and then so does this one.
 */
export function moveSpotDraft(store: WordsStore, postId: string, from: Spot, to: Spot): void {
  const read = (key: string) => store.read(key);
  const draft = draftOn(read, postId, from);
  if (draft && spotPart(from) === spotPart(to)) return putDraft(store, postId, { ...draft, spot: to });
  if (!draft || draftOn(read, postId, to)) return;
  putDraft(store, postId, { id: spotPart(to), spot: to, text: draft.text, ...withIt(draft) });
  putDraft(store, postId, { id: spotPart(from), text: "" });
}

// Spot drafts share a stored list. A pending request belongs to this app run only, never to a reopened list.
const sending = new Set<string>();

export async function whileSendingComment<T>(id: string, send: () => Promise<T>): Promise<T> {
  sending.add(id);
  try {
    return await send();
  } finally {
    sending.delete(id);
  }
}

/** The comment on a part as it is sent: with an id that is kept, so pressing Send again after a lost answer sends it once. */
export function spotOnce<B extends object>(store: WordsStore, postId: string, spot: Spot, body: B): B & { send_id: string } {
  const draft = draftOn((key) => store.read(key), postId, spot);
  const tried = tryOf({ send_id: draft?.send_id, body: draft?.body }, body);
  if (draft) keepSpotDraft(store, postId, spot, draft.text, tried);
  return { ...body, send_id: tried.send_id };
}

/**
 * Ends the try of a comment on a part. Its words go when they are the ones that were sent; others stay for a new
 * comment, and so do all when it was taken back (without sent).
 */
export function endSpotTry(store: WordsStore, postId: string, spot: Spot, sendId: string, sent?: string): void {
  const draft = draftOn((key) => store.read(key), postId, spot);
  if (!draft || draft.send_id !== sendId) return;
  const text = draft.text.trim() === sent ? "" : draft.text;
  const files = sent === undefined ? draft.files : notSent(draft);
  const artifacts = sent === undefined ? draft.artifacts : artifactsNotSent(draft);
  putDraft(store, postId, { id: draft.id, spot: draft.spot, text, ...withIt({ files, artifacts }) });
}

const triedBody = (body: string | null | undefined) =>
  JSON.parse(body || "{}") as { kind?: string; text?: string; files?: FileRef[]; artifacts?: string[] };

/** The artifacts added since the last try. */
function artifactsNotSent(draft: SpotDraft): string | undefined {
  const went = triedBody(draft.body).artifacts ?? [];
  return artifactsText(keptArtifacts(draft).filter((a) => !went.includes(a.id)));
}

/** The files added since the last try. The same bytes under another name, or once more, are another file. */
function notSent({ body, files }: SpotDraft): KeptFile[] {
  const went = (triedBody(body).files ?? []).map(fileSaid);
  return (files ?? []).filter(({ ref }) => {
    const at = ref ? went.indexOf(fileSaid(ref)) : -1;
    if (at >= 0) went.splice(at, 1);
    return at < 0;
  });
}

/** Whether the server has a begun comment as it stands now, and not as it was before a change. */
function spotArrived(draft: SpotDraft, view: ThreadView): boolean {
  const { id, send_id, body, text } = draft;
  if (!send_id || !view.replies.some((r) => r.send_id === send_id && (!r.author || r.author.you))) return false;
  return saidOn(triedBody(body), text.trim(), (spot) => spotPart(spot) === id) && !notSent(draft).length && !artifactsNotSent(draft);
}

/** The versions with begun comments on parts that arrived after all, though their answers got lost. */
export function arrivedSpots(view: ThreadView, read: (key: string) => Words): string[] {
  return view.posts.map((p) => p.id).filter((id) => spotDrafts(read, id).some((d) => spotArrived(d, view)));
}

/** Takes the begun comments off the device that arrived. Call it whenever the artifact is read again. */
export function settleSpots(view: ThreadView, store: WordsStore): void {
  const read = (key: string) => store.read(key);
  for (const id of arrivedSpots(view, read))
    keepSpots(
      store,
      id,
      spotDrafts(read, id).filter((d) => !spotArrived(d, view)),
    );
}

/** The spot a draft is on. One kept without it is on the part its id names. */
function spotOf({ id, spot }: SpotDraft): Spot {
  if (spot) return spot;
  const [, attachment, rest = ""] = /^(-?\d+):([^]*)$/.exec(id) ?? [];
  const picture = /:(Image \d+|Before|After|)$/.exec(rest);
  const block = picture ? rest.slice(0, picture.index) : rest;
  return { attachment: Number(attachment ?? id), ...(block ? { block } : {}), ...(picture?.[1] ? { quote: picture[1] } : {}) };
}

function aboutSpot(spot: Spot, post: PostView): string {
  return spot.attachment < 0 ? placeName({ label: (spot.block ?? "").replace(/^text:/, "") }) : describeSpot(spot, post);
}

const isPoint = (s: Spot) => s.x !== undefined || s.line !== undefined || s.time_ms !== undefined;

/** Where a comment goes when its part is chosen again: the exact spot its words were begun on, if there was one. */
export function begunSpot(read: (key: string) => Words, postId: string, spot: Spot): Spot {
  const begun = draftOn(read, postId, spot)?.spot;
  return begun && isPoint(begun) && !isPoint(spot) ? begun : spot;
}

/** A comment begun on a version and neither sent nor collected. */
export interface BegunComment {
  key: string;
  postId: string;
  text: string;
  /** What it is about, in words. */
  about: string;
  /** Where to open it again; none for one on the whole version. */
  place?: CommentPlace;
}

/** The comments written here on any version and not sent, for the artifact to say so and lead back to them. */
export function begunComments(view: Pick<ThreadView, "posts">, read: (key: string) => Words): BegunComment[] {
  return view.posts.flatMap((post): BegunComment[] => {
    const key = wordsKey.comment(post.id);
    const whole = read(key);
    const said = (text: string | null | undefined, files: readonly KeptFile[] = []) =>
      text?.trim() || files[0]?.name || answerWords.yourComment;
    return [
      ...(written(whole) && !whole.sending
        ? [{ key, postId: post.id, text: said(whole.text, keptFiles(whole.files)), about: answerWords.wholeVersion }]
        : []),
      ...spotDrafts(read, post.id).map((draft) => {
        const spot = spotOf(draft);
        const heading = spot.attachment < 0 ? (spot.block ?? "").replace(/^text:/, "") : undefined;
        const { attachment, block } = spot;
        return {
          key: `${wordsKey.spots(post.id)}/${draft.id}`,
          postId: post.id,
          text: said(draft.text, draft.files),
          about: aboutSpot(spot, post),
          place: heading === undefined ? { label: describeSpot({ attachment, block }, post), spot } : { label: heading },
        };
      }),
    ];
  });
}

/** What a comment that waits says, with how many files it has; without words it is named by its files. */
export function commentWords({ text, files = [] }: QueuedComment): string {
  const [first, ...more] = files;
  if (!text && first) return more.length ? `${first.name} and ${more.length} more` : first.name;
  return [text, first && countFiles(files.length)].filter(Boolean).join(" · ");
}

/** Where a comment points, in the words the version uses for it. */
export function commentPart(comment: QueuedComment, post: PostView | undefined): string | undefined {
  if (comment.spot) return describeSpot(comment.spot, post);
  return postParts(post).find((p) => p.key === comment.part)?.label;
}
