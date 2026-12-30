import { useLayoutEffect, useRef, useState } from "react";
import { doneLine, placeOf, questionWords, shownIn, titleAsks, type Asked, type AskedSpot } from "@cadenza/app-state";
import type { PostView } from "@cadenza/app-transport/api";
import { AnsweredCard } from "../cards/AnsweredCard.tsx";
import { AskCard } from "../cards/AskCard.tsx";
import { answeredBy, askedBy } from "../GoesTo.tsx";
import { ReadCard } from "../member/ReadCard.tsx";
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
  /** The artifact's title, on the page above. */
  title?: string;
  /** Somebody else's, which you can only view: nothing here is yours to answer. */
  viewsOnly?: boolean;
}

function Card({ item, questions, agent, access, posts, notify, title, viewsOnly }: Omit<SpotProps, "onList"> & { item: Asked }) {
  const { q, state } = item;
  const asker = askedBy(q.asked_by, access, agent);
  if (viewsOnly && (state === "open" || state === "waiting")) return <ReadCard q={q} posts={posts} />;
  const titled = questions.asked.length === 1 && titleAsks(q, title);
  const undo = notify.reopening;
  const reopening = undo && item.reply?.id === undo.reply && !undo.failed && !viewsOnly;
  if (state === "open" || reopening) {
    const first = questions.asked.find((a) => a.state === "open");
    const singleFile = questions.asked.length === 1 && item.at && !item.at.block;
    return (
      <AskCard
        q={q}
        {...asker}
        notify={notify}
        canQueue={notify.reopening?.question !== q.id && questions.canQueue}
        explain={!singleFile && first?.q.id === q.id}
        place={placeOf(questions.asked, q.id)}
        titled={titled}
      />
    );
  }
  if (state === "waiting") return <WaitingCard q={q} titled={titled} />;
  if (state === "withdrawn") return <WithdrawnCard q={q} agent={asker.agent} />;
  const card = questions.answers.find((c) => c.question.id === q.id);
  if (!card) return null;
  if (viewsOnly) return <ReadCard q={q} reply={card.reply} posts={posts} />;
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
  // Undo can come from the toast instead of this card. The next number belongs here.
  const takingBack = props.notify.reopening?.question === q.id;
  useLayoutEffect(() => {
    if (takingBack) box.current?.querySelector<HTMLElement>("[role=radio]")?.focus();
  }, [takingBack]);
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
  const [expanded, setExpanded] = useState(false);
  const toggle = props.viewsOnly && questionWords.toggleGroup(spot.items.length, expanded);
  const shown = shownIn(spot.items, props.questions.current);
  const done = spot.items.filter((a) => a !== shown && a.state !== "open" && a.state !== "waiting");
  const few = done.length <= FEW;
  const visible = spot.items.filter((a) => (props.viewsOnly ? !toggle || expanded : a === shown || (few && done.includes(a))));
  const gone = done.filter((a) => a.state === "withdrawn").length;
  return (
    <>
      {toggle && (
        <button type="button" className="cz-link cz-show-questions" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
          {toggle}
        </button>
      )}
      {visible.map((a) => (
        <Shown key={a.q.id} item={a} {...props} />
      ))}
      {!props.viewsOnly && !few && (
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
