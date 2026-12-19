import { useState, type FormEvent } from "react";
import { agoText } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useKeys } from "../../../app/keys.tsx";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import { inReadingPane } from "../keys.ts";
import type { Notify } from "../notify.ts";

/**
 * A question from the agent (plan §5.4): pick one of its choices (1–9), add
 * an optional note, Send. The message after sending has Undo, which takes the
 * answer back while the agent hasn't picked it up.
 */
export function AskCard({ q, agent, keys, notify }: { q: QuestionView; agent: string; keys: boolean; notify: Notify }) {
  const { client } = useServices();
  const [choice, setChoice] = useState<string | null>(null);
  const [note, setNote] = useState("");
  const choices = q.choices ?? [];

  const send = useAction(async () => {
    const out = await client.call("answer", {
      params: { id: q.id },
      body: { choice: choice ?? undefined, text: note.trim() || undefined },
    });
    notify.done(`Sent to ${agent}`, async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  });

  useKeys(
    keys
      ? {
          pick: (e) => {
            if (!inReadingPane(e.target)) return false;
            const choice = choices[Number(e.key) - 1];
            if (!choice) return false;
            setChoice(choice);
          },
        }
      : {},
  );

  const canSend = !!choice || !!note.trim();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (canSend) void send.run();
  };

  return (
    <section className="cz-ask" aria-label={`${agent} asks`} id={`ask-${q.id}`}>
      <div className="cz-ask-who">
        <span>{agent} asks</span>
        <span className="cz-mono">{agoText(q.created_at)}</span>
      </div>
      <Html className="cz-ask-q" html={q.text_html} />
      <form onSubmit={submit}>
        {choices.length > 0 && (
          <div className="cz-choices" role="radiogroup" aria-label="Choices">
            {choices.map((c, i) => (
              <button
                type="button"
                role="radio"
                aria-checked={choice === c}
                key={c}
                className="cz-choice"
                onClick={() => setChoice(choice === c ? null : c)}
              >
                <span className="cz-radio" aria-hidden="true" />
                <span className="cz-choice-text">{c}</span>
                {i < 9 && (
                  <kbd className="cz-key" aria-hidden="true">
                    {i + 1}
                  </kbd>
                )}
              </button>
            ))}
          </div>
        )}
        {(choices.length === 0 || choice !== null || note !== "") && (
          <textarea
            className="cz-field"
            rows={1}
            aria-label={choices.length ? "Add a note (optional)" : "Your answer"}
            placeholder={choices.length ? "Add a note (optional)" : "Your answer"}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && (e.ctrlKey || e.metaKey) && canSend) void send.run();
            }}
          />
        )}
        <div className="cz-send">
          <span className="cz-muted">{choices.length ? "Optional" : ""}</span>
          <button type="submit" className="cz-btn primary" disabled={!canSend || send.busy}>
            {send.busy ? "Sending…" : "Send"}
          </button>
        </div>
        <ErrorText error={send.error} />
      </form>
    </section>
  );
}
