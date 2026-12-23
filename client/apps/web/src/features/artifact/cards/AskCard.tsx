import { useEffect, useState, type FormEvent, type KeyboardEvent } from "react";
import { agoText, answerWords } from "@cadenza/app-state";
import type { QuestionView } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { ANSWER_PREFIX } from "./answers.ts";
import { useServices } from "../../../app/services.tsx";
import { Html } from "../post/Html.tsx";
import type { Notify } from "../notify.ts";

function readDraft(key: string): { choice: string | null; note: string } {
  try {
    const raw = JSON.parse(sessionStorage.getItem(key) ?? "null") as { choice?: unknown; note?: unknown } | null;
    return { choice: typeof raw?.choice === "string" ? raw.choice : null, note: typeof raw?.note === "string" ? raw.note : "" };
  } catch {
    return { choice: null, note: "" };
  }
}

function writeDraft(key: string, choice: string | null, note: string): void {
  try {
    if (!choice && !note) sessionStorage.removeItem(key);
    else sessionStorage.setItem(key, JSON.stringify({ choice, note }));
  } catch {
    // Storage blocked: the answer just isn't kept over a reload.
  }
}

/** The answers, a note and Send; again sends it as a correction. Undo takes it back while the agent hasn't picked it up. */
export function AnswerForm({ q, agent, notify, again = false }: { q: QuestionView; agent: string; notify: Notify; again?: boolean }) {
  const { client } = useServices();
  // A half-written answer survives a reload: kept in this tab until it's sent.
  const key = `${ANSWER_PREFIX}${q.id}${again ? ".again" : ""}`;
  const [choice, setChoiceState] = useState<string | null>(() => readDraft(key).choice);
  const [note, setNoteState] = useState(() => readDraft(key).note);
  const keep = (c: string | null, n: string) => writeDraft(key, c, n);
  const setChoice = (c: string | null) => {
    setChoiceState(c);
    keep(c, note);
  };
  const setNote = (n: string) => {
    setNoteState(n);
    keep(choice, n);
  };
  const choices = q.choices ?? [];

  const send = useAction(async () => {
    const out = await client.call("answer", {
      params: { id: q.id },
      body: { choice: choice ?? undefined, text: note.trim() || undefined, ...(again ? { again } : {}) },
    });
    writeDraft(key, null, "");
    notify.done(again ? answerWords.correctionSent(agent) : `Sent to ${agent}`, async () => {
      await client.call("reply-take-back", { params: { id: out.reply } });
      notify.changed();
    });
  });

  // A reload while the answer is on its way would drop it without a word: the browser asks first.
  const sending = send.busy;
  useEffect(() => {
    if (!sending) return;
    const hold = (e: BeforeUnloadEvent) => {
      e.preventDefault();
      e.returnValue = "";
    };
    window.addEventListener("beforeunload", hold);
    return () => window.removeEventListener("beforeunload", hold);
  }, [sending]);

  const canSend = !!choice || !!note.trim();
  const submit = (e: FormEvent) => {
    e.preventDefault();
    if (canSend) void send.run();
  };
  // In the answers the arrows choose another one, and enter on the chosen one sends.
  const onChoiceKey = (e: KeyboardEvent<HTMLButtonElement>, at: number) => {
    const all = [...(e.currentTarget.parentElement?.querySelectorAll<HTMLElement>("[role=radio]") ?? [])];
    const move = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (move) {
      const to = (at + move + all.length) % all.length;
      setChoice(choices[to] ?? null);
      all[to]?.focus();
    } else if (e.key === "Enter" && choices[at] === choice && !send.busy) void send.run();
    else return;
    e.preventDefault();
  };

  return (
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
              onClick={() => setChoice(c)}
              onKeyDown={(e) => onChoiceKey(e, i)}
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
          <kbd aria-hidden="true">enter</kbd>
        </button>
      </div>
      <ErrorText error={send.error} />
    </form>
  );
}

/** A question from the agent. */
export function AskCard({ q, agent, notify }: { q: QuestionView; agent: string; notify: Notify }) {
  return (
    <section className="cz-ask" aria-label={`${agent} asks`} id={`ask-${q.id}`}>
      <div className="cz-ask-who">
        <span>{agent} asks</span>
        <span className="cz-mono">{agoText(q.created_at)}</span>
      </div>
      <Html className="cz-ask-q" html={q.text_html} />
      <AnswerForm q={q} agent={agent} notify={notify} />
    </section>
  );
}
