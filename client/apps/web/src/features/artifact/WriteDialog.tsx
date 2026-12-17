import { useState, type FormEvent } from "react";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { Dialog } from "./ui/Dialog.tsx";

/** A dialog with one text box and a send button: a comment, or what should change. Ctrl Enter sends. */
export function WriteDialog({
  title,
  placeholder,
  hint,
  action,
  disabled = false,
  onClose,
  onSend,
}: {
  title: string;
  placeholder: string;
  hint: string;
  action: string;
  disabled?: boolean;
  onClose: () => void;
  onSend: (text: string) => Promise<void>;
}) {
  const [text, setText] = useState("");
  const send = useAction(onSend);
  const ok = !!text.trim() && !send.busy && !disabled;
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (ok) void send.run(text.trim());
  };
  return (
    <Dialog title={title} onClose={onClose}>
      <form onSubmit={submit}>
        <textarea
          className="cz-field"
          rows={4}
          aria-label={title}
          placeholder={placeholder}
          value={text}
          data-autofocus
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && ok) void send.run(text.trim());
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
