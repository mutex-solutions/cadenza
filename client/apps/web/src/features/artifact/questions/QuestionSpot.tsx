import { useLayoutEffect, useRef } from "react";
import { doneLine, shownIn, type Asked, type AskedSpot } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { AnsweredCard } from "../cards/AnsweredCard.tsx";
import { AskCard } from "../cards/AskCard.tsx";
import type { Notify } from "../notify.ts";
import type { Questions } from "./useQuestions.ts";
import { WaitingCard } from "./WaitingCard.tsx";
import { WithdrawnCard } from "./WithdrawnCard.tsx";

/** More answered questions than this in one place are one line instead of a pile of cards. */
const FEW = 3;

export interface SpotProps {
  questions: Questions;
  agent: string;
  posts: PostView[];
  notify: Notify;
  onList: () => void;
}

function Card({ item, questions, agent, posts, notify }: Omit<SpotProps, "onList"> & { item: Asked }) {
  const { q, state } = item;
  if (state === "open") return <AskCard q={q} agent={agent} notify={notify} canQueue={questions.canQueue} />;
  if (state === "waiting") return <WaitingCard q={q} />;
  if (state === "withdrawn") return <WithdrawnCard q={q} agent={agent} />;
  const card = questions.answers.find((c) => c.question.id === q.id);
  return card ? <AnsweredCard card={card} agent={agent} posts={posts} notify={notify} /> : null;
}

/** The question a place shows. When its answer replaces the form that had the focus, the focus stays on its card. */
function Shown({ item, ...props }: Omit<SpotProps, "onList"> & { item: Asked }) {
  const box = useRef<HTMLDivElement>(null);
  const inside = useRef(false);
  const { q, state } = item;
  const { at } = props.questions;
  useLayoutEffect(() => {
    const now = document.activeElement;
    if (!inside.current || (now && now !== document.body)) return;
    const card = box.current?.querySelector<HTMLElement>(".cz-ask");
    if (!card) return;
    card.tabIndex = -1;
    card.focus({ preventScroll: true });
  }, [state]);
  const used = () => {
    inside.current = true;
    at(q.id);
  };
  return (
    <div
      ref={box}
      data-question={q.id}
      onFocus={used}
      onClickCapture={used}
      onBlur={(e) => {
        // Going somewhere else, as opposed to the focused button being taken away.
        if (e.relatedTarget && !e.currentTarget.contains(e.relatedTarget)) inside.current = false;
      }}
    >
      <Card item={item} {...props} />
    </div>
  );
}

/**
 * One place with questions: the one you are at or the next open one, and the ones that are done. They keep their order,
 * so nothing moves when you answer or use one.
 */
export function QuestionSpot({ spot, onList, ...props }: SpotProps & { spot: AskedSpot }) {
  const shown = shownIn(spot.items, props.questions.current);
  const done = spot.items.filter((a) => a !== shown && a.state !== "open" && a.state !== "waiting");
  const few = done.length <= FEW;
  const gone = done.filter((a) => a.state === "withdrawn").length;
  return (
    <>
      {spot.items
        .filter((a) => a === shown || (few && done.includes(a)))
        .map((a) => (
          <Shown key={a.q.id} item={a} {...props} />
        ))}
      {!few && (
        <p className="cz-elsewhere">
          {doneLine(done.length - gone, gone)}
          {" · "}
          <button type="button" className="cz-link" onClick={onList}>
            Show
          </button>
        </p>
      )}
    </>
  );
}
