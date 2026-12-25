import type { KeyboardEvent } from "react";

/** One answer to pick. hint is the key that picks it, as shown beside it. */
export interface Choice {
  value: string;
  label: string;
  /** Small text under it, e.g. that the agent recommends it, and why. */
  note?: string;
  hint?: string;
  /** A letter that picks it, besides its number. */
  shortcut?: string;
}

/** The answers as one radio group: the arrows choose another one, and enter on the chosen one sends. */
export function ChoiceList({
  choices,
  picked,
  onPick,
  onSend,
}: {
  choices: readonly Choice[];
  picked: string | null;
  onPick: (value: string) => void;
  onSend: () => void;
}) {
  const onKey = (e: KeyboardEvent<HTMLButtonElement>, at: number) => {
    const all = [...(e.currentTarget.parentElement?.querySelectorAll<HTMLElement>("[role=radio]") ?? [])];
    const move = e.key === "ArrowRight" || e.key === "ArrowDown" ? 1 : e.key === "ArrowLeft" || e.key === "ArrowUp" ? -1 : 0;
    if (e.ctrlKey || e.metaKey || e.altKey) return;
    if (move) {
      const to = (at + move + all.length) % all.length;
      const next = choices[to];
      if (next) onPick(next.value);
      all[to]?.focus();
    } else if (e.key === "Enter" && choices[at]?.value === picked) onSend();
    else return;
    e.preventDefault();
  };
  return (
    <div className="cz-choices" role="radiogroup" aria-label="Choices">
      {choices.map((c, i) => (
        <button
          type="button"
          role="radio"
          aria-checked={picked === c.value}
          aria-keyshortcuts={c.shortcut}
          key={c.value}
          className="cz-choice"
          onClick={() => onPick(c.value)}
          onKeyDown={(e) => onKey(e, i)}
        >
          <span className="cz-radio" aria-hidden="true" />
          <span className="cz-choice-text">
            {c.label}
            {c.note && <small>{c.note}</small>}
          </span>
          {c.hint && (
            <kbd className="cz-key" aria-hidden="true">
              {c.hint}
            </kbd>
          )}
        </button>
      ))}
    </div>
  );
}
