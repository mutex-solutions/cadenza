import { answerWords, type Membership } from "@cadenza/app-state";
import type { ThreadView } from "@cadenza/app-transport/api";
import { useUnsent } from "./answers.ts";
import { UnsentCard } from "./UnsentCard.tsx";

/** What you were writing on an artifact that closed while it was on screen: nothing else leads to it any more. */
export function WordsLeft({ view, owner }: { view: ThreadView; owner?: Membership["owner"] }) {
  const unsent = useUnsent(view, undefined, owner, true);
  return (
    <div className="cz-cards">
      {unsent.map((u) => (
        <UnsentCard key={u.key} unsent={{ ...u, why: answerWords.unsent.gone }} />
      ))}
    </div>
  );
}
