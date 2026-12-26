import { useContext } from "react";
import { agoText, questionWords, recommendedNote } from "@cadenza/app-state";
import type { PostView, QuestionView, ReplyView } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { AskedText } from "../cards/AskedText.tsx";
import { answerWithNames } from "../mentions/replyWords.tsx";
import { SentFiles } from "../post/SentFiles.tsx";
import { WritersContext } from "../writers.ts";
import "./readCard.css";

/** A question on somebody else's artifact with nothing to press: what was asked, its choices, and the answer it got. */
export function ReadCard({ q, reply, posts }: { q: QuestionView; reply?: ReplyView; posts: PostView[] }) {
  const { who } = useContext(WritersContext);
  const choices = reply || q.review ? [] : (q.choices ?? []);
  return (
    <section className="cz-ask answered" aria-label={reply ? S.member.answered : questionWords.questions} id={`ask-${q.id}`}>
      <AskedText q={q} instead={reply?.question_text} whole />
      {q.proposal_html && q.reason && <p className="cz-hint">{q.reason}</p>}
      {choices.length > 0 && (
        <ul className="cz-read-choices">
          {choices.map((c) => (
            <li key={c}>
              {c}
              {c === q.recommend && <small>{recommendedNote(q.reason)}</small>}
            </li>
          ))}
        </ul>
      )}
      <span className="cz-answered-text">
        {reply ? answerWithNames({ ...reply, files: undefined }, posts, who(reply)) : S.member.open}
        <SentFiles files={reply?.files} />
        <small className="cz-deliv">{agoText((reply ?? q).created_at)}</small>
      </span>
    </section>
  );
}
