import { useEffect, useMemo, useRef, useState, type Dispatch, type SetStateAction } from "react";
import {
  agentLabel,
  barOf,
  commentRecipient,
  correctionRecipient,
  goesWith,
  recipient,
  wordsKey,
  questionWords,
  sendsLine,
  spotsOf,
  stepOpen,
  togetherLine,
  tooMuchLine,
  type Asked,
  type Goes,
  type QueuedComment,
  type WordsStore,
} from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import type { HostQuestion } from "../../../lib/hostQuestions";
import type { ReadingPlace } from "../../../lib/readingPlace";
import { foldedCard, inPlace, questionCard } from "../../../lib/questionCard";
import type { useEditors } from "../Recipient";
import { ALL, useAnswering, type QuestionSheet } from "./useAnswering";
import { useAsked } from "./useAsked";

/** How long the bar says "All answered" before it goes. */
const DONE_MS = 4000;

/** Whether the bar shows, and what it says beside the queue. It goes once there is nothing left to do on this version. */
function useBar(bar: ReturnType<typeof barOf>, asked: readonly Asked[], postId: string | undefined): { show: boolean; text: string } {
  const steps = bar.show && bar.steps;
  const shownOn = useRef<string | undefined>(undefined);
  const [done, setDone] = useState(false);
  const answered = !bar.open && !bar.waiting && asked.some((a) => a.state === "answered" || a.state === "skipped");
  useEffect(() => {
    const was = shownOn.current;
    shownOn.current = steps ? postId : undefined;
    if (bar.show || !answered || was !== postId) return;
    setDone(true);
    const timer = setTimeout(() => setDone(false), DONE_MS);
    return () => {
      clearTimeout(timer);
      setDone(false);
    };
  }, [steps, bar.show, answered, postId]);
  if (bar.show) return { show: true, text: steps ? [bar.position, bar.left].filter(Boolean).join(" · ") : "" };
  return { show: done, text: bar.left };
}

/** Why what waits can't go: the server hasn't said it takes several things at once, or it doesn't, or nobody gets it. */
function heldBy(
  waiting: number,
  { together, unreached }: Pick<ReturnType<typeof useAnswering>, "together" | "unreached">,
  stuck: Goes["who"],
): { held: string; heldQuietly: boolean } {
  const untold = waiting ? togetherLine(together, unreached) : "";
  return {
    held: untold || (stuck ? (stuck.choices.length ? questionWords.chooseWho : stuck.line) : ""),
    // Nothing you can change: the server hasn't answered yet, or can't be reached.
    heldQuietly: !!untold && together === undefined,
  };
}

/** Who gets each answer and comment, and the name each question shows. */
function goesIn(
  view: ThreadView | undefined,
  postId: string | undefined,
  agent: string,
  access: ReturnType<typeof useEditors>["access"],
  store: WordsStore,
) {
  const post = view?.posts.find((p) => p.id === postId);
  return {
    goesOf: (a: Asked, again = false): Goes =>
      again
        ? goesWith(correctionRecipient(a.reply?.to, access), undefined)
        : goesWith(recipient(a.q.asked_by, access), store.read(wordsKey.answer(a.q.id)).to),
    commentGoes: (c: QueuedComment): Goes => goesWith(post && commentRecipient(post, access), c.to),
    /** Who asked, or who has the answer. */
    agentOf: ({ q, reply }: Asked): string => {
      const name = reply?.to?.agent ?? q.asked_by?.agent;
      return name ? agentLabel(name) : agent;
    },
  };
}

/** Everything the artifact screen shows and does about the questions of the version on screen. */
export function useQuestions(o: {
  view?: ThreadView;
  postId?: string;
  agent: string;
  /** Who can edit the artifact. */
  editors: ReturnType<typeof useEditors>;
  /** Where you were on this screen. */
  place: ReadingPlace;
  setSheet: Dispatch<SetStateAction<QuestionSheet | null>>;
  /** toTop brings the question at the top into view; seek says that the page is about to be asked where one is. */
  toTop: () => void;
  seek: (id: string) => void;
}) {
  const { view, postId, agent, editors } = o;
  const at = useAsked(view, postId, o.place);
  const { asked, comments, current, store } = at;
  const { goesOf, commentGoes, agentOf } = goesIn(view, postId, agent, editors.access, store);
  const answering = useAnswering(at, { ...o, goesOf, commentGoes, agentOf, reload: editors.reload });
  const bar = barOf(asked, current, comments.length);
  const barShown = useBar(bar, asked, postId);
  // A new object looks again, also for the question looked for before.
  const [find, setFind] = useState<{ id: string } | null>(null);

  const many = asked.filter((a) => a.state !== "withdrawn");
  const card = (a: Asked): HostQuestion =>
    questionCard(a, store.read, {
      agent: agentOf(a),
      goes: goesOf(a),
      position: many.length > 1 && many.includes(a) ? `${many.indexOf(a) + 1} of ${many.length}` : "",
      posts: view?.posts ?? [],
      together: !!answering.together,
      canQueue: answering.canQueue,
      busy: answering.busy === a.q.id || (a.state === "waiting" && answering.busy === ALL),
      error: answering.errors[a.q.id],
    });

  const spots = spotsOf(asked);
  const inPage = JSON.stringify(
    spots.flatMap(({ key, at: place, items }) => {
      if (!place) return [];
      const { cards, folded } = inPlace(items, current);
      return [...cards.map(card), ...(folded ? [foldedCard(key, place, folded)] : [])];
    }),
  );
  const placed = useMemo(() => JSON.parse(inPage) as HostQuestion[], [inPage]);

  const go = (id: string) => {
    at.setCurrent(id);
    if (!asked.find((a) => a.q.id === id)?.at) return o.toTop();
    o.seek(id);
    setFind({ id });
  };
  const step = (dir: 1 | -1) => {
    const id = bar.steps && stepOpen(asked, current, dir);
    return id ? () => go(id) : undefined;
  };
  const waits = asked.filter((a) => a.state === "waiting");
  const stuck = [...waits.map((a) => goesOf(a)), ...comments.map(commentGoes)].find((g) => g.blocked)?.who;
  return {
    ...at,
    ...answering,
    bar: barShown,
    agentOf,
    goesOf,
    commentGoes,
    pickFor: (a: Asked, to: string) => store.keep(wordsKey.answer(a.q.id), { ...store.read(wordsKey.answer(a.q.id)), to }),
    ...heldBy(bar.waiting, answering, stuck),
    waiting: bar.waiting,
    /** What goes with your decision, or why it can't go yet. */
    sends: tooMuchLine(waits.length, comments.length) || sendsLine(waits.length, comments.length),
    card,
    top: inPlace(spots.find((s) => !s.at)?.items ?? [], current),
    placed,
    find,
    go,
    previous: step(-1),
    next: step(1),
  };
}

export type Questions = ReturnType<typeof useQuestions>;
