// What a question's card says and which buttons it has. The page (hostQuestions.ts) and the app's own card draw the same
// one, so a question works the same at its part and at the top.
import {
  agoText,
  answerSummary,
  askedText,
  answerWords,
  attachArtifactWords,
  keptArtifacts,
  canSend,
  isAnothers,
  mayChange,
  attachWords,
  MAX_ARTIFACTS,
  doneLine,
  keptFiles,
  notPickedUp,
  questionWords,
  recommendedNote,
  shownIn,
  titleAsks,
  waitingAnswer,
  withdrawnLine,
  wordsKey,
  type Asked,
  type Membership,
  type Who,
  type Goes,
  type Place,
  type ProposalDecision,
  type Words,
} from "@cadenza/app-state";
import type { PostView, QuestionView } from "@cadenza/app-transport/api";
import type { HostQuestion } from "./hostQuestions";

/** More finished questions than this in one place are one line instead of a pile of cards. */
const FEW = 3;

/** What a place shows: the question you are at or the next open one, then the finished ones, or a line that counts them. */
export function inPlace(items: readonly Asked[], current: string | undefined): { cards: Asked[]; folded: string } {
  const shown = shownIn(items, current);
  const done = items.filter((a) => a !== shown && a.state !== "open" && a.state !== "waiting");
  const cards = shown ? [shown] : [];
  if (done.length <= FEW) return { cards: [...cards, ...done], folded: "" };
  const gone = done.filter((a) => a.state === "withdrawn").length;
  return { cards, folded: doneLine(done.length - gone, gone) };
}

/** The line that counts the finished questions of a part, as the page draws it. */
export function foldedCard(key: string, at: Place, folded: string): HostQuestion {
  return { id: `done:${key}`, at, head: folded, html: "", open: false, choices: [], buttons: [{ act: "list", label: "Show" }] };
}

export interface CardContext {
  /** Who asks, as a name. */
  agent: string;
  /** "3 of 16"; empty when it is the only one. */
  position: string;
  posts: PostView[];
  /** The artifact's title right above, when this is the only question. */
  title?: string;
  /** The server takes several answers at once, so questions can be skipped. */
  together: boolean;
  /** Answers can wait here: true too while the server can't be reached. */
  canQueue: boolean;
  /** Say above the buttons what Add to queue and Skip do. */
  explain?: boolean;
  busy: boolean;
  error?: string;
  /** Files attached to the answer still go up. */
  goingUp?: boolean;
  /** Who gets the answer. */
  goes?: Goes;
  /** Names who answered. */
  who: Who;
  /** Set on somebody else's artifact. */
  owner?: Membership["owner"];
  /** Who can answer beside you: a line, "" for nobody. */
  answering: string;
  attachTo?: string;
}

const DECISIONS: readonly ProposalDecision[] = ["approve", "change", "reject"];

/** The words with one choice of the card tapped: a second tap on it clears it. */
export function choose(q: QuestionView, words: Words, index: number): Words {
  if (q.proposal_html) {
    const decision = DECISIONS[index];
    return { ...words, decision: words.decision === decision ? undefined : decision, sending: undefined, failed: undefined };
  }
  const choice = q.choices?.[index];
  return { ...words, choice: words.choice === choice ? undefined : choice, sending: undefined, failed: undefined };
}

/** What the field for your own words is for. */
export function wordsLabel(q: QuestionView, words: Words): string {
  if (q.proposal_html) return words.decision === "change" ? questionWords.newWording : questionWords.addNote;
  return words.choice ? questionWords.addNote : questionWords.writeYourOwn;
}

export function choicesOf(q: QuestionView, words: Words): HostQuestion["choices"] {
  if (q.proposal_html) return DECISIONS.map((d) => ({ text: questionWords[d], on: words.decision === d }));
  return (q.choices ?? []).map((c) => ({
    text: c,
    on: words.choice === c,
    ...(q.recommend === c ? { tag: recommendedNote(q.reason) } : {}),
  }));
}

/** The reason written for a change to a proposal. */
const whyOf = (words: Words) => (words.decision === "change" ? (words.why?.trim() ?? "") : "");

/** What to know before you answer: who else can, and what an attached artifact does. */
function beforeOf(words: Words, c: CardContext): Partial<HostQuestion> {
  const list = keptArtifacts(words);
  const lines = [
    c.answering,
    list.length ? attachArtifactWords.reads(list, "that computer", true) : "",
    list.length && c.canQueue ? attachArtifactWords.notQueued : "",
  ];
  const before = lines.filter(Boolean).join("\n\n");
  return before ? { before } : {};
}

/** The form of an open question, or of an answer given again. */
function formOf(q: QuestionView, words: Words, c: CardContext): Partial<HostQuestion> {
  const label = wordsLabel(q, words);
  const note = words.note?.trim() ? (words.note ?? "") : "";
  const count = keptFiles(words.files).length;
  const nobody = !!c.goes?.blocked;
  const off = c.busy || nobody || !!c.goingUp || !canSend(q, words);
  return {
    ...(words.failed && !words.sending && !c.error ? { state: answerWords.notSentYet } : {}),
    choices: choicesOf(q, words),
    attach: {
      count,
      label: attachWords.clip(count),
      picture: attachWords.library,
      off: c.busy,
      ...(c.attachTo ? { artifact: attachArtifactWords.action, full: keptArtifacts(words).length >= MAX_ARTIFACTS } : {}),
    },
    words: { text: [note || label, whyOf(words)].filter(Boolean).join("\n"), empty: !note, label },
    // An artifact can't wait: then the line above says so instead.
    ...(c.explain && c.together && c.canQueue && !keptArtifacts(words).length ? { hint: questionWords.queueHint } : {}),
    buttons: [
      ...(c.together ? [{ act: "skip" as const, label: questionWords.skip, off: c.busy || nobody }] : []),
      ...(c.canQueue ? [{ act: "queue" as const, label: questionWords.addToQueue, off: off || !!words.artifacts }] : []),
      { act: "send", label: questionWords.send, main: true, off },
    ],
  };
}

/** What is said about an answer the server has. */
function answeredOf(a: Asked, c: CardContext): Partial<HostQuestion> {
  const { reply } = a;
  if (!reply) return {};
  const skipped = a.state === "skipped";
  const again = skipped ? questionWords.answerAfterAll : answerWords.again;
  const who = c.who(reply);
  const change = isAnothers(who) ? answerWords.takeBack : questionWords.change;
  const got = reply.delivered ? `${c.agent} has it` : notPickedUp(reply);
  return {
    said: answerSummary(reply, c.posts, who),
    state: [agoText(reply.created_at), reply.correction ? answerWords.correction : "", got].filter(Boolean).join(" · "),
    buttons: mayChange(reply, c.owner)
      ? [reply.delivered ? { act: "again", label: again, off: c.busy } : { act: "take-back", label: skipped ? again : change, off: c.busy }]
      : [],
  };
}

export function questionCard(a: Asked, read: (key: string) => Words, c: CardContext): HostQuestion {
  const { q } = a;
  const words = read(wordsKey.answer(q.id));
  const card: HostQuestion = {
    id: q.id,
    at: a.at ?? { attachment: 0 },
    head: [c.position, q.group, `${c.agent} asks`].filter(Boolean).join(" · "),
    html: (a.state === "open" || a.state === "waiting") && titleAsks(q, c.title) ? "" : askedText(q),
    ...(q.proposal_html ? { proposal: q.proposal_html } : {}),
    open: a.state === "open",
    choices: [],
    buttons: [],
    ...(c.error ? { error: c.error } : {}),
  };
  if (a.state === "withdrawn")
    return {
      ...card,
      head: questionWords.withdrawn,
      state: [withdrawnLine(c.agent), q.closed_at ? agoText(q.closed_at) : ""].filter(Boolean).join(" · "),
    };
  if (a.state === "answered" || a.state === "skipped") return { ...card, ...answeredOf(a, c) };
  // Beside the choice it recommends, or here for a proposal.
  if (q.reason && q.proposal_html) card.reason = q.reason;
  if (c.goes?.who) card.goes = c.goes;
  if (a.state === "open") return { ...card, ...beforeOf(words, c), ...formOf(q, words, c) };
  return {
    ...card,
    said: waitingAnswer(q, words),
    state: questionWords.waiting,
    buttons: [
      { act: "change", label: questionWords.change, off: c.busy },
      { act: "take-out", label: questionWords.takeOut, off: c.busy },
    ],
  };
}
