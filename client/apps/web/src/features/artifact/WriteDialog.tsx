import { useRef, useState, type FormEvent, type ReactNode } from "react";
import { answerWords, lastTry, sameWords, sendWords, TakenBackError, written, type Once, type PostPart } from "@cadenza/app-state";
import { errorLine } from "@cadenza/app-transport";
import type { FileRef } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { LazyAttachRow } from "./attach/LazyAttachRow.tsx";
import { useAttached } from "./attach/useAttached.ts";
import { useAnswers } from "./cards/answers.ts";
import { Dialog } from "./ui/Dialog.tsx";

/**
 * A dialog with one text box and a send button: a comment, or what should change, and on which part when it lists
 * some. Ctrl Enter sends. Closed without sending, it still has the text when it opens again.
 */
export function WriteDialog({
  keepAs,
  pointed = false,
  title,
  field,
  placeholder,
  hint,
  action,
  about,
  warning,
  disabled = false,
  optional = false,
  edge,
  parts = [],
  onClose,
  onPress,
  onSend,
  waits,
}: {
  /** What the unsent text belongs to: a question or a version. */
  keepAs: string;
  /** It is about one part already, which files alone don't say enough about. */
  pointed?: boolean;
  title: string;
  /** The name of the text box, when the title is not it. */
  field?: string;
  placeholder: string;
  hint: ReactNode;
  action: string;
  /** What the words are about: the question, or the version. */
  about?: ReactNode;
  /** What changed since it opened. */
  warning?: string;
  disabled?: boolean;
  /** onSend only puts it in the queue: its files are still needed. */
  waits?: boolean;
  /** Sends without words too: something else goes with it. */
  optional?: boolean;
  /** Where it stands when what it is about should stay in sight; else in the middle. */
  edge?: "top" | "bottom";
  /** The parts of the version the text can point at; a second press on the picked one lets go of it. */
  parts?: PostPart[];
  onClose: () => void;
  /** Send was pressed; onSend follows once the files are up. */
  onPress?: () => void;
  /** once gives a comment its id, so that pressing again after a lost answer sends it once. The files are all up. */
  onSend: (text: string, part: PostPart | undefined, once: Once, files: FileRef[]) => Promise<void>;
}) {
  const answers = useAnswers();
  const [text, setText] = useState(() => answers.read(keepAs).text ?? "");
  const [part, setPart] = useState(() => parts.find((p) => p.key === answers.read(keepAs).part));
  // Also here: once the artifact shows that a comment arrived, its kept words go, while this dialog may still show them.
  const tried = useRef(lastTry(answers.read(keepAs)));
  const change = (t: string, p: PostPart | undefined) => {
    setText(t);
    setPart(p);
    const { files } = answers.read(keepAs);
    // Emptied, it was thrown away: the same words written again are a new comment.
    if (!t.trim() && !files) tried.current = {};
    answers.keep(keepAs, { text: t, part: p?.key, files, ...tried.current });
  };
  const attached = useAttached(keepAs, () => send.setError(null));
  const send = useAction(async () => {
    onPress?.();
    // It arrived though its answer got lost, and the page dropped the kept words: with the same files it stays the same comment.
    const arrived = !written(answers.read(keepAs)) && tried.current.body;
    const files = arrived ? ((JSON.parse(arrived) as { files?: FileRef[] }).files ?? []) : await attached.settle();
    // Another tab may have sent the same words since this one opened.
    const last = lastTry(answers.read(keepAs));
    if (last.send_id) tried.current = last;
    const words = { text, part: part?.key, files: answers.read(keepAs).files, ...tried.current };
    // Words typed while a file still went up are not the ones being sent, and stay.
    const keep = sameWords(answers.read(keepAs), words) ? answers.whileSending(keepAs, words) : () => undefined;
    const tracked =
      (once: Once): Once =>
      (body) => {
        const sent = once(body);
        tried.current = { send_id: sent.send_id, body: JSON.stringify(body) };
        return sent;
      };
    await sendWords(keep, words, (once) => onSend(text.trim(), part, tracked(once), files)).catch((e: unknown) => {
      if (e instanceof TakenBackError) tried.current = {};
      throw e;
    });
    if (waits) attached.queued();
    else attached.sent();
  });
  // Files go alone too, but what points at a part needs words.
  const enough = optional || !!text.trim() || (attached.files.length > 0 && !part && !pointed);
  const ok = enough && !send.busy && !disabled && !attached.files.some((f) => f.state === "up");
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok) void send.run();
  };
  return (
    <Dialog title={title} edge={edge} onClose={onClose}>
      <form className="cz-write" onSubmit={submit} {...attached.takes(send.busy)}>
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
          aria-label={field ?? title}
          placeholder={placeholder}
          value={text}
          data-autofocus
          onChange={(e) => change(e.target.value, part)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && ok) void send.run();
          }}
        />
        <LazyAttachRow attached={attached} off={send.busy} needsWords={!enough} said={send.error ? errorLine(send.error) : undefined} />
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
