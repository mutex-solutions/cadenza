import { useState, type FormEvent } from "react";
import { answerWords, type PostPart } from "@cadenza/app-state";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./ui/Dialog.tsx";

/**
 * A dialog with one text box and a send button: a comment, or what should change, and on which part when it lists
 * some. Ctrl Enter sends.
 */
export function WriteDialog({
  title,
  placeholder,
  hint,
  action,
  disabled = false,
  parts = [],
  onClose,
  onSend,
}: {
  title: string;
  placeholder: string;
  hint: string;
  action: string;
  disabled?: boolean;
  /** The parts of the version the text can point at; a second press on the picked one lets go of it. */
  parts?: PostPart[];
  onClose: () => void;
  onSend: (text: string, spot?: PostPart["spot"]) => Promise<void>;
}) {
  const [text, setText] = useState("");
  const [part, setPart] = useState<PostPart>();
  const send = useAction(() => onSend(text.trim(), part?.spot));
  const ok = !!text.trim() && !send.busy && !disabled;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok) void send.run();
  };
  return (
    <Dialog title={title} onClose={onClose}>
      <form onSubmit={submit}>
        {parts.length > 0 && (
          <div className="cz-parts" role="group" aria-label={answerWords.whichPart}>
            <span className="cz-hint">{answerWords.whichPart}</span>
            {parts.map((p) => (
              <button
                key={p.key}
                type="button"
                className="cz-part"
                aria-pressed={part?.key === p.key}
                onClick={() => setPart(part?.key === p.key ? undefined : p)}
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
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && ok) void send.run();
          }}
        />
        <p className="cz-hint">{hint}</p>
        <ErrorText error={send.error} />
        <button type="submit" className="cz-btn primary wide" disabled={!ok}>
          {action}
        </button>
      </form>
    </Dialog>
  );
}
