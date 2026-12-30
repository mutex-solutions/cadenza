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
  stepTo,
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
import type { Writers } from "../writers";
import { ALL, useAnswering, type QuestionSheet } from "./useAnswering";
import { useAsked } from "./useAsked";
import { useInView } from "./useInView";
import { useQueueHint } from "./useQueueHint";

/** How long the bar says "All answered" before it goes. */
const DONE_MS = 4000;

/** Whether the bar shows, and what it says beside the queue. It goes once there is nothing left to do on this version. */
function useBar(
  bar: ReturnType<typeof barOf>,
  asked: readonly Asked[],
  postId: string | undefined,
): { show: boolean; text: string; overall?: string } {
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
  if (bar.counts && !bar.show) return { show: false, text: "" };
  if (steps && bar.counts) return { show: true, text: bar.position, overall: bar.left };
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
  reader: string | undefined,
) {
  const post = view?.posts.find((p) => p.id === postId);
  return {
    goesOf: (a: Asked, again = false): Goes =>
      again
        ? goesWith(correctionRecipient(a.reply?.to, access), undefined)
        : goesWith(recipient(a.q.asked_by, access), store.read(wordsKey.answer(a.q.id)).to),
    commentGoes: (c: QueuedComment): Goes => goesWith(post && commentRecipient(post, access, reader), c.to),
    /** Who asked, or who has the answer. */
    agentOf: ({ q, reply }: Asked): string => {
      const name = reply?.to?.agent ?? q.asked_by?.agent;
      return name ? agentLabel(name) : agent;
    },
  };
}

/** The way to a question: the screen goes to one at the top itself, and asks the page where one in it is. */
function useGoing(asked: readonly Asked[], pick: (id: string) => void, o: { toTop: () => void; seek: (id: string) => void }) {
  // A new object looks again, also for the question looked for before.
  const [find, setFind] = useState<{ id: string } | null>(null);
  const go = (id: string) => {
    pick(id);
    if (!asked.find((a) => a.q.id === id)?.at) return o.toTop();
    o.seek(id);
    setFind({ id });
  };
  return { find, go };
}

/** The questions the page shows at their parts. The same list while nothing about them changed. */
function usePlaced(spots: ReturnType<typeof spotsOf>, current: string | undefined, card: (a: Asked) => HostQuestion): HostQuestion[] {
  const inPage = JSON.stringify(
    spots.flatMap(({ key, at: place, items }) => {
      if (!place) return [];
      const { cards, folded } = inPlace(items, current);
      return [...cards.map(card), ...(folded ? [foldedCard(key, place, folded)] : [])];
    }),
  );
  return useMemo(() => JSON.parse(inPage) as HostQuestion[], [inPage]);
}

/** Why Send all failed. offline: no fault of anybody, so it is said quietly. */
function whyFailed(error: string | undefined) {
  const offline = error === questionWords.noConnection || error === questionWords.maybeSent;
  return { failed: offline ? "" : error, offline: offline ? error : "" };
}

interface QuestionOptions {
  view?: ThreadView;
  postId?: string;
  page?: string;
  agent: string;
  /** Who can edit the artifact. */
  editors: ReturnType<typeof useEditors>;
  writers: Writers;
  /** Where you were on this screen. */
  place: ReadingPlace;
  setSheet: Dispatch<SetStateAction<QuestionSheet | null>>;
  /** toTop brings the question at the top into view; seek says that the page is about to be asked where one is. */
  toTop: () => void;
  seek: (id: string) => void;
  /** Where the screen is, to name the question on it. */
  screen: Parameters<typeof useInView>[2];
}

/** Everything the artifact screen shows and does about the questions of the version on screen. */
export function useQuestions(o: QuestionOptions) {
  const { view, postId, agent, editors } = o;
  const [was] = useState(o.place.question);
  const { setCurrent, ...at } = useAsked(view, postId, o.place);
  const { asked, comments, current, store } = at;
  const spots = spotsOf(asked);
  const top = inPlace(spots.find((s) => !s.at)?.items ?? [], current);
  const inView = useInView(asked, top.cards[0]?.q.id, o.screen, was);
  const named = inView.named ?? current;
  const pick = (id: string) => {
    setCurrent(id);
    inView.goTo(id);
  };
  const { goesOf, commentGoes, agentOf } = goesIn(view, postId, agent, editors.access, store, o.writers.reader);
  const answering = useAnswering({ ...at, setCurrent: pick }, { ...o, goesOf, commentGoes, agentOf, reload: editors.reload });
  const bar = barOf(asked, named, comments.length, o.page);
  const hint = useQueueHint(asked);
  const barShown = useBar(bar, asked, postId);

  const many = asked.filter((a) => a.state !== "withdrawn");
  const card = (a: Asked): HostQuestion =>
    questionCard(a, store.read, {
      agent: agentOf(a),
      ...o.writers,
      goes: goesOf(a),
      position: many.length > 1 && many.includes(a) ? `${many.indexOf(a) + 1} of ${many.length}` : "",
      posts: view?.posts ?? [],
      ...(asked.length === 1 ? { title: view?.thread.title } : {}),
      together: !!answering.together,
      canQueue: answering.canQueue,
      explain: hint.on === a.q.id,
      goingUp: answering.goesUp(a.q.id),
      busy: answering.busy === a.q.id || (a.state === "waiting" && answering.busy === ALL),
      error: answering.errors[a.q.id],
    });

  const placed = usePlaced(spots, current, card);
  const { find, go } = useGoing(asked, pick, o);
  const step = (dir: 1 | -1) => {
    const id = bar.steps && stepTo(asked, current, named, dir);
    return id ? () => go(id) : undefined;
  };
  const waits = asked.filter((a) => a.state === "waiting");
  const stuck = [...waits.map((a) => goesOf(a)), ...comments.map(commentGoes)].find((g) => g.blocked)?.who;
  return {
    ...at,
    ...answering,
    act: (...[id, what, ...more]: Parameters<typeof answering.act>) => {
      hint.acted(what);
      answering.act(id, what, ...more);
    },
    bar: barShown,
    counts: bar.counts,
    agentOf,
    goesOf,
    commentGoes,
    pickFor: (a: Asked, to: string) => store.keep(wordsKey.answer(a.q.id), { ...store.read(wordsKey.answer(a.q.id)), to }),
    ...heldBy(bar.waiting, answering, stuck),
    ...whyFailed(bar.waiting ? answering.errors[ALL] : ""),
    waiting: bar.waiting,
    /** What goes with your decision, or why it can't go yet. */
    sends: tooMuchLine(waits.length, comments.length) || sendsLine(waits.length, comments.length),
    card,
    top,
    inView,
    placed,
    find,
    go,
    previous: step(-1),
    next: step(1),
  };
}

export type Questions = ReturnType<typeof useQuestions>;
