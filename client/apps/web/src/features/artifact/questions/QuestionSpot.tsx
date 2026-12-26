import { useLayoutEffect, useRef } from "react";
import { doneLine, shownIn, type Asked, type AskedSpot } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { AnsweredCard } from "../cards/AnsweredCard.tsx";
import { AskCard } from "../cards/AskCard.tsx";
import { answeredBy, askedBy } from "../GoesTo.tsx";
import type { Notify } from "../notify.ts";
import type { AccessData } from "../useArtifactAccess.ts";
import type { Questions } from "./useQuestions.ts";
import { WaitingCard } from "./WaitingCard.tsx";
import { WithdrawnCard } from "./WithdrawnCard.tsx";

/** More answered questions than this in one place are one line instead of a pile of cards. */
const FEW = 3;

export interface SpotProps {
  questions: Questions;
  /** The artifact's agent; each card names the agent that asked, when the server says who. */
  agent: string;
  access: AccessData;
  posts: PostView[];
  notify: Notify;
  onList: () => void;
}

function Card({ item, questions, agent, access, posts, notify }: Omit<SpotProps, "onList"> & { item: Asked }) {
  const { q, state } = item;
  const asker = askedBy(q.asked_by, access, agent);
  if (state === "open") {
    const first = questions.asked.find((a) => a.state === "open");
    return <AskCard q={q} {...asker} notify={notify} canQueue={questions.canQueue} explain={first?.q.id === q.id} />;
  }
  if (state === "waiting") return <WaitingCard q={q} />;
  if (state === "withdrawn") return <WithdrawnCard q={q} agent={asker.agent} />;
  const card = questions.answers.find((c) => c.question.id === q.id);
  if (!card) return null;
  // By its reply: a correction that arrived is a card of its own, with the form closed.
  return (
    <AnsweredCard key={card.reply.id} card={card} {...answeredBy(card.reply.to, q.asked_by, access, agent)} posts={posts} notify={notify} />
  );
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
