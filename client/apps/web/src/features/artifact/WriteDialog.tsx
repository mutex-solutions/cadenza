import { useState, type FormEvent, type ReactNode } from "react";
import { answerWords, sendWords, type PostPart } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useAnswers } from "./cards/answers.ts";
import { Dialog } from "./ui/Dialog.tsx";

/**
 * A dialog with one text box and a send button: a comment, or what should change, and on which part when it lists
 * some. Ctrl Enter sends. Closed without sending, it still has the text when it opens again.
 */
export function WriteDialog({
  keepAs,
  title,
  placeholder,
  hint,
  action,
  about,
  warning,
  disabled = false,
  optional = false,
  parts = [],
  onClose,
  onSend,
}: {
  /** What the unsent text belongs to: a question or a version. */
  keepAs: string;
  title: string;
  placeholder: string;
  hint: ReactNode;
  action: string;
  /** What the words are about: the question, or the version. */
  about?: ReactNode;
  /** What changed since it opened. */
  warning?: string;
  disabled?: boolean;
  /** Sends without words too: something else goes with it. */
  optional?: boolean;
  /** The parts of the version the text can point at; a second press on the picked one lets go of it. */
  parts?: PostPart[];
  onClose: () => void;
  onSend: (text: string, part?: PostPart) => Promise<void>;
}) {
  const answers = useAnswers();
  const [text, setText] = useState(() => answers.read(keepAs).text ?? "");
  const [part, setPart] = useState(() => parts.find((p) => p.key === answers.read(keepAs).part));
  const change = (t: string, p: PostPart | undefined) => {
    setText(t);
    setPart(p);
    answers.keep(keepAs, { text: t, part: p?.key });
  };
  const send = useAction(async () => {
    const words = { text, part: part?.key };
    await sendWords(answers.whileSending(keepAs, words), words, () => onSend(text.trim(), part));
  });
  const ok = (optional || !!text.trim()) && !send.busy && !disabled;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok) void send.run();
  };
  return (
    <Dialog title={title} onClose={onClose}>
      <form onSubmit={submit}>
        {about}
        {parts.length > 0 && (
          <div className="cz-parts" role="group" aria-label={answerWords.whichPart}>
            <span className="cz-hint">{answerWords.whichPart}</span>
            {parts.map((p) => (
              <button
                key={p.key}
                type="button"
                className="cz-part"
                aria-pressed={part?.key === p.key}
                onClick={() => change(text, part?.key === p.key ? undefined : p)}
              >
                {p.label}
              </button>
            ))}
          </div>
        )}
        <textarea
          className="cz-field"
          rows={4}
          aria-label={title}
          placeholder={placeholder}
          value={text}
          data-autofocus
          onChange={(e) => change(e.target.value, part)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && ok) void send.run();
          }}
        />
        {typeof hint === "string" ? <p className="cz-hint">{hint}</p> : hint}
        {warning && (
          <p className="cz-hint" role="status">
            {warning}
          </p>
        )}
        <ErrorText error={send.error} />
        {!send.busy && !send.error && !!answers.read(keepAs).failed && (
          <p className="cz-hint" role="status">
            {answerWords.notSentYet}
          </p>
        )}
        <button type="submit" className="cz-btn primary wide" disabled={!ok}>
          {action}
        </button>
      </form>
    </Dialog>
  );
}
