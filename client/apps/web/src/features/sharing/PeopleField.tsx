/**
 * A field that takes several people: a box for each, by Enter, a comma or a pasted list. What a person is, and what
 * they are chosen for, is up to the PeopleList it is given.
 */
import { useLayoutEffect, useRef, useSyncExternalStore, type ClipboardEvent, type KeyboardEvent, type RefObject } from "react";
import { fullLine, nameOn, peoplePlaceholder, TELL_PEOPLE, type PeopleList, type PersonBox } from "@cadenza/app-state";
import { composing, Icon } from "@cadenza/ui-web";
import { inView, sendButton } from "../../app/inView.ts";
import type { useOffers } from "../names/useOffers.tsx";

export function PeopleField({
  people,
  on,
  label,
  tell,
  input,
  offers,
  wrong,
}: {
  people: PeopleList;
  /** The server their @names are on, when it is another one. */
  on?: string;
  /** What the field takes, for a screen reader. */
  label: string;
  /** They are told about something, and get nothing of their own. */
  tell?: boolean;
  input: RefObject<HTMLInputElement | null>;
  /** Whom the server offers for what is typed. */
  offers?: Pick<ReturnType<typeof useOffers>, "input" | "onKey" | "ask" | "close">;
  /** Together they can't be sent to; the form says why. */
  wrong?: boolean;
}) {
  const state = useSyncExternalStore(people.subscribe, people.getState);
  // A long list pushes the input down the dialog: it stays in view.
  const shown = useRef(0);
  const n = state.boxes.length;
  useLayoutEffect(() => {
    if (n > shown.current) inView(sendButton(input.current), input.current);
    shown.current = n;
  }, [n, input]);
  const onKey = (e: KeyboardEvent<HTMLInputElement>) => {
    if (composing(e.nativeEvent) || offers?.onKey(e)) return;
    // In the empty field Enter is the form's, but not one still held down from adding somebody.
    if (e.key === "Enter" && (state.typed || e.repeat)) {
      e.preventDefault();
      if (e.repeat) return;
      people.add();
      offers?.close();
    }
    // Not while the key is held down: clearing a word would take the boxes too.
    if (e.key === "Backspace" && !state.typed && !e.repeat) people.removeLast();
  };
  const onPaste = (e: ClipboardEvent<HTMLInputElement>) => {
    const { selectionStart, selectionEnd } = e.currentTarget;
    if (!people.paste(e.clipboardData.getData("text"), selectionStart ?? 0, selectionEnd ?? 0)) return;
    e.preventDefault();
    offers?.close();
  };
  const back = (change: () => void) => () => {
    change();
    input.current?.focus();
    // The focus asked for the text from before the change.
    offers?.ask(people.getState().typed);
  };
  const full = fullLine(state);
  const hint = peoplePlaceholder(state, tell ? TELL_PEOPLE : undefined);
  return (
    <div className="people">
      {/* In place of the placeholder where the field is too narrow for it: a placeholder is cut, this wraps. */}
      <span className="people-hint" aria-hidden="true">
        {hint}
      </span>
      <div className="people-box" data-wrong={wrong ? "" : undefined}>
        {state.boxes.length > 0 && (
          <ul aria-label="People added">
            {state.boxes.map((b) => (
              <Person
                key={b.id}
                box={b}
                on={on}
                busy={state.busy}
                onChange={back(() => people.change(b.id))}
                onRemove={back(() => people.remove(b.id))}
              />
            ))}
          </ul>
        )}
        <input
          {...offers?.input}
          ref={input}
          value={state.typed}
          onChange={(e) => {
            people.type(e.target.value);
            offers?.ask(people.getState().typed);
          }}
          onKeyDown={onKey}
          onPaste={onPaste}
          placeholder={hint}
          aria-label={label}
          aria-invalid={wrong || undefined}
          autoCapitalize="none"
          autoComplete="off"
          spellCheck={false}
        />
      </div>
      {full && <small>{full}</small>}
      <span className="sr-only" role="status">
        {state.said}
      </span>
    </div>
  );
}

function Person({
  box,
  on,
  busy,
  onChange,
  onRemove,
}: {
  box: PersonBox;
  on?: string;
  busy: boolean;
  onChange: () => void;
  onRemove: () => void;
}) {
  const why = box.wrong ?? box.failed;
  return (
    <li data-bad={why ? "" : undefined}>
      <span>
        {why ? (
          <button type="button" className="people-name" aria-label={`Change ${box.name}`} disabled={busy} onClick={onChange}>
            {box.name}
          </button>
        ) : (
          nameOn(box.name, on)
        )}
        {why && <small>{why}</small>}
      </span>
      <button type="button" className="people-x" aria-label={`Remove ${box.name}`} disabled={busy} onClick={onRemove}>
        <Icon name="close" size={16} />
      </button>
    </li>
  );
}
