import { useCallback, useContext, useEffect, useMemo, useRef, useState, useSyncExternalStore } from "react";
import {
  artifactCards,
  askedOn,
  barOf,
  commentsOf,
  sendQueue,
  sentLine,
  settleSend,
  stepTo,
  togetherLine,
  waitingNow,
  waitsStill,
  type AnsweredCard,
  type Asked,
  type Place,
  type Pressed,
  type QueuedComment,
  type ReviewDecision,
} from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import type { PostViewer } from "@cadenza/viewer";
import { useAction } from "@cadenza/ui-web";
import { useServices } from "../../../app/services.tsx";
import { attachingOf } from "../attach/useAttached.ts";
import { aloneInBrowser, subscribeAnswers, useAnswers } from "../cards/answers.ts";
import { keepHere, readHere } from "../here.ts";
import type { Notify } from "../notify.ts";
import { unanswered } from "../useWhenBack.ts";
import { WritersContext } from "../writers.ts";
import { useCanQueue } from "./useCanQueue.ts";
import { useInView } from "./useInView.ts";

/** The questions of the version on screen, where you are among them, and what waits to be sent. */
export interface Questions {
  asked: Asked[];
  /** What you answered already, questions and reviews. */
  answers: AnsweredCard[];
  comments: QueuedComment[];
  /** The question you used last, else the first open one at the top: its place shows it. The bar can name another, on screen. */
  current?: string;
  bar: ReturnType<typeof barOf>;
  /** The server takes a queue, Skip and proposals; undefined until it has said so. */
  canQueue?: boolean;
  /** Why what waits can't go. Empty when it can, or nothing waits. */
  held: string;
  /** You used this question: its place keeps showing it, also once it is answered. */
  at: (id: string) => void;
  /** Goes to a question: it shows in its place, in view and with the focus. */
  goTo: (id: string) => void;
  /** Goes to the next or previous one still to answer; false when there is none. */
  step: (dir: 1 | -1) => boolean;
  /** What waits now, for a send that brings its files up first. */
  pressed: () => Pressed | undefined;
  /** Sends what waits, or waited at the press, with your decision on the version when there is one. */
  send: (review?: ReviewDecision, pressed?: Pressed) => Promise<void>;
  sending: ReturnType<typeof useAction<[], void>>;
}

/** Brings a question into view and gives its card the focus, so the keys for answers work there. */
function focusQuestion(id: string): void {
  const place = [...document.querySelectorAll<HTMLElement>("[data-question]")].find((el) => el.dataset.question === id);
  const card = place?.querySelector<HTMLElement>(".cz-ask") ?? place;
  if (!card) return;
  card.tabIndex = -1;
  card.scrollIntoView?.({ block: card.offsetHeight > window.innerHeight * 0.7 ? "start" : "center" });
  card.focus({ preventScroll: true });
}

/** What waits, as text that changes with it. Only that draws the page again, not every letter typed. */
function useQueued(view: ThreadView, postId: string | undefined): string {
  const answers = useAnswers();
  return useSyncExternalStore(subscribeAnswers, () =>
    JSON.stringify([
      view.questions.map((q) => {
        const words = answers.read(q.id);
        return words.queued ? words : null;
      }),
      commentsOf(answers.read, postId),
    ]),
  );
}

/** Sending what waits on a version, alone or with your decision on it. */
function useSending(
  view: ThreadView,
  postId: string | undefined,
  agent: string,
  notify: Notify,
): Pick<Questions, "pressed" | "send" | "sending"> {
  const answers = useAnswers();
  const services = useServices();
  const { client, sync } = services;
  const pressed = () => (postId ? waitingNow({ store: answers, view, postId }) : undefined);
  const send = useCallback(
    async (review?: ReviewDecision, waited?: Pressed) => {
      if (!postId) return;
      const out = await sendQueue({
        client,
        store: answers,
        view,
        postId,
        review,
        pressed: waited,
        files: attachingOf(services),
        alone: aloneInBrowser,
        refresh: () => sync.refreshThread(view.thread.id),
      });
      if (out) notify.done(sentLine(agent, out.open));
    },
    [services, client, sync, answers, view, postId, agent, notify],
  );
  const [last, setLast] = useState<{ postId: string; was: Pressed }>();
  const sending = useAction(async () => {
    const was = pressed();
    setLast(was && postId ? { postId, was } : undefined);
    await send(undefined, was);
  });
  const { error, setError } = sending;
  // A connection alone says nothing about whether the batch went through.
  const over = unanswered(error) && !!last && !waitsStill({ store: answers, view, postId: last.postId }, last.was);
  useEffect(() => {
    if (over) setError(null);
  }, [over, setError]);
  return { pressed, send, sending };
}

/** Goes to a question once the page has drawn it; a new object goes again. */
function useJump(asked: Asked[], viewer: PostViewer | null, name: (id: string) => void) {
  const [jump, setJump] = useState<{ id: string }>();
  const jumped = useRef(jump);
  useEffect(() => {
    if (!jump || jump === jumped.current) return;
    jumped.current = jump;
    // Its part may be on another page or folded: that opens first, without a step for Back, as with the pages' arrows.
    const part = asked.find((a) => a.q.id === jump.id)?.at;
    if (part) viewer?.showSpot(part, "replace");
    focusQuestion(jump.id);
    name(jump.id);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- only a new jump goes anywhere
  }, [jump]);
  return setJump;
}

export function useQuestions({
  view,
  postId,
  viewer,
  page,
  agent,
  notify,
}: {
  view: ThreadView;
  postId?: string;
  /** Draws the version; until it is there, or where it doesn't show a part, a question goes to the top. */
  viewer: PostViewer | null;
  page?: string;
  agent: string;
  notify: Notify;
}): Questions {
  const answers = useAnswers();
  const { judge } = useContext(WritersContext);
  const [picked, setPicked] = useState(() => readHere().question);
  const queue = useQueued(view, postId);
  const asked = useMemo(
    () => askedOn(view, postId, answers.read, (p: Place) => !viewer || !!viewer.placeAfter(p.attachment, p.block, p.page)),
    // eslint-disable-next-line react-hooks/exhaustive-deps -- queue stands for the kept words askedOn reads
    [view, postId, viewer, queue, answers],
  );
  // eslint-disable-next-line react-hooks/exhaustive-deps -- as above
  const comments = useMemo(() => commentsOf(answers.read, postId), [postId, queue, answers]);
  const { canQueue, unreached } = useCanQueue(
    view.questions.some((q) => q.status === "open" || answers.read(q.id).queued) || comments.length > 0,
  );
  // Until you use one you are at the question on top; at none when the first is further down, so next goes to it.
  const first = asked.find((a) => a.state === "open");
  const current = asked.some((a) => a.q.id === picked) ? picked : first?.at ? undefined : first?.q.id;

  const { named = current, goTo: name } = useInView(asked, picked);
  const setJump = useJump(asked, viewer, name);

  useEffect(() => void settleSend(view, answers), [view, answers]);

  const latest = view.posts.at(-1)?.id;
  const at = useCallback(
    (id: string) => {
      setPicked(id);
      name(id);
      keepHere({ post: postId, latest, question: id });
    },
    [postId, latest, name],
  );
  const goTo = useCallback(
    (id: string) => {
      at(id);
      setJump({ id });
    },
    [at, setJump],
  );
  const { pressed, send, sending } = useSending(view, postId, agent, notify);
  const bar = useMemo(() => barOf(asked, named, comments.length, page), [asked, named, comments.length, page]);
  useEffect(() => {
    if (bar.counts) viewer?.countQuestions(bar.counts);
  }, [viewer, bar.counts]);
  return {
    asked,
    answers: artifactCards(view, postId, judge).answered,
    comments,
    current,
    canQueue,
    held: bar.waiting ? togetherLine(canQueue, unreached) : "",
    bar,
    at,
    goTo,
    step: (dir) => {
      const to = stepTo(asked, current, named, dir);
      if (to) goTo(to);
      return !!to;
    },
    pressed,
    send,
    sending,
  };
}
