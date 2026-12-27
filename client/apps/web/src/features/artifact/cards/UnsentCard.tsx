import { useEffect, useRef, useState } from "react";
import { answerWords, askedText, type Unsent } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { copyKeysHint, copyText, selectText } from "../../../app/clipboard.ts";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import { useAnswers } from "./answers.ts";

/**
 * Words written for a question, or a comment, that can't be sent any more: why, and the words to copy. When the box they were being
 * typed in went away, they take its focus, so the next letters don't press the page's keys.
 */
export function UnsentCard({ unsent }: { unsent: Unsent }) {
  const { toaster } = useServices();
  const answers = useAnswers();
  const { key, question, text, why } = unsent;
  const box = useRef<HTMLTextAreaElement>(null);
  const [typedIn] = useState(() => document.activeElement?.closest(question ? ".cz-ask form" : ".cz-write"));
  useEffect(() => {
    if (typedIn && !typedIn.isConnected) box.current?.focus();
  }, [typedIn]);
  const copy = async () => {
    const ok = await copyText(text);
    if (!ok && box.current) selectText(box.current);
    toaster.show(ok ? S.toast.copied : copyKeysHint());
  };
  return (
    <section className="cz-ask" aria-label={answerWords.notSent} aria-labelledby={`unsent-${key} unsent-q-${key}`} id={`unsent-${key}`}>
      <div className="cz-ask-who">
        <span>{answerWords.notSent}</span>
      </div>
      {question ? (
        <Html className="cz-ask-q" id={`unsent-q-${key}`} html={askedText(question)} />
      ) : (
        <p className="cz-ask-q" id={`unsent-q-${key}`}>
          {answerWords.yourComment}
        </p>
      )}
      <p className="cz-hint" role="status">
        {why}
      </p>
      <textarea
        ref={box}
        className="cz-field"
        rows={Math.min(6, text.split("\n").length + 1)}
        readOnly
        aria-label="What you wrote"
        value={text}
      />
      <div className="cz-send two">
        <button type="button" className="cz-btn" onClick={() => answers.keep(key, {})}>
          Discard
        </button>
        <button type="button" className="cz-btn primary" onClick={() => void copy()}>
          Copy
        </button>
      </div>
    </section>
  );
}
