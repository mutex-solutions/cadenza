/**
 * A field for a key, a username or a code, for a page or a program that is not Cadenza. Password managers may fill it when
 * the person asks them to. Its text is hidden by its style and it can't be written to until it is touched: with a real
 * password field browsers put this site's own password there, and offer to save what was typed, whatever its
 * `autocomplete` says. What is typed is never in the page's markup: React keeps no value of it.
 */
import {
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type ClipboardEvent,
  type CSSProperties,
  type DragEvent,
  type SyntheticEvent,
} from "react";
import { oneLine, type FieldNote } from "@cadenza/app-state/keys/fields";
import type { AskedField } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";

/** What is typed stays in the field, as in a password field. */
const keep = (e: SyntheticEvent) => e.preventDefault();

const hidden = {
  // Here and not in a style sheet: a sheet that didn't load would show the key.
  style: { WebkitTextSecurity: "disc" } as CSSProperties,
  "aria-roledescription": agentKeys.card.secretField,
  onCopy: keep,
  onCut: keep,
};

/** No service of the browser gets what is typed: not its translation, nor its help with writing. */
const unread = { translate: "no", writingsuggestions: "false", autoCapitalize: "off", autoCorrect: "off", spellCheck: false } as const;

const KINDS: Record<AskedField["kind"], { name?: string; autoComplete: string }> = {
  username: { name: "username", autoComplete: "username" },
  password: { name: "password", autoComplete: "current-password" },
  otp: { name: "one-time-code", autoComplete: "one-time-code" },
  // "off" also keeps it out of what a browser writes down to open its tabs again.
  token: { autoComplete: "off" },
  other: { autoComplete: "off" },
  // A passkey is never typed: its card has no field.
  passkey: { autoComplete: "off" },
};

export interface KeyFieldProps {
  field: AskedField;
  index: number;
  label: string;
  /** What the agent calls it, small beside the label. */
  called?: string;
  /** What to know about it while one types. */
  hint?: string;
  /** Where its value goes, e.g. $PGUSER. */
  place?: string;
  /** False once it was emptied: then the field is emptied too. */
  filled: boolean;
  /** How often everything was emptied. Each time the field is a new one: Undo brings back what an emptied one held. */
  emptied: number;
  note?: FieldNote;
  /** One key alone, whose note is about keys. */
  alone: boolean;
  onText: (text: string) => void;
}

export function KeyField({ field, index, label, called, hint, place, filled, emptied, note, alone, onText }: KeyFieldProps) {
  const input = useRef<HTMLInputElement>(null);
  const id = `agent-key-${index}`;
  const focused = useRef(false);
  // Which of its fields was touched. Another field, and the new one after it was emptied, is shut until it is itself.
  const [touched, setTouched] = useState<number>();
  useEffect(() => {
    if (!filled && input.current?.value) input.current.value = "";
  }, [filled, note]);
  // A field that is taken away would hold its text for as long as anything holds the field.
  useLayoutEffect(() => {
    const mine = input.current;
    if (focused.current) mine?.focus();
    return () => {
      if (mine) mine.value = "";
    };
  }, [emptied]);
  const touch = () => {
    // At once, and not with the next drawing: a manager may write in the same moment.
    if (input.current) input.current.readOnly = false;
    setTouched(emptied);
  };
  /** The field would make one wrong line of several. */
  const refuse = (e: ClipboardEvent | DragEvent, text: string) => {
    if (oneLine(text) !== undefined) return;
    e.preventDefault();
    if (input.current) input.current.value = "";
    onText(text);
  };
  const secret = field.kind !== "username" && field.kind !== "otp";
  const canHide = globalThis.CSS?.supports("-webkit-text-security", "disc");
  const { name = `field-${index}`, autoComplete } = KINDS[field.kind];
  const { lines, linesOther, ...words } = agentKeys.card.fields;
  return (
    <div className="fld key-fld">
      <label htmlFor={id}>
        <span>
          {label}
          {called && (
            <small>
              {" "}
              <bdi>{called}</bdi>
            </small>
          )}
        </span>
        {place && <code>{place}</code>}
      </label>
      <input
        key={emptied}
        ref={input}
        id={id}
        name={name}
        type={secret && !canHide ? "password" : "text"}
        {...(secret && canHide ? hidden : {})}
        className={`field mono${field.kind === "otp" ? " key-code" : ""}`}
        // A browser writes the text of its pages to its disk, a password among it, unless this is off. It has to be the
        // field's own: Safari's engine asks the form only where the field says nothing. A manager needs to know the kind
        // only while the field is empty.
        autoComplete={filled ? "off" : autoComplete}
        inputMode={field.kind === "otp" ? "numeric" : undefined}
        enterKeyHint="next"
        {...unread}
        readOnly={touched !== emptied}
        onPointerDown={touch}
        onFocus={() => {
          focused.current = true;
          touch();
        }}
        onBlur={() => (focused.current = false)}
        onDragOver={touch}
        onDragStart={keep}
        onPaste={(e) => refuse(e, e.clipboardData.getData("text/plain"))}
        onDrop={(e) => refuse(e, e.dataTransfer.getData("text/plain"))}
        onInput={(e) => onText(e.currentTarget.value)}
        aria-describedby={hint ? `${id}-hint ${id}-note` : `${id}-note`}
      />
      {hint && (
        <p id={`${id}-hint`} className="key-hint">
          {hint}
        </p>
      )}
      <p id={`${id}-note`} className="key-note" role="status">
        {note === "lines" ? (alone ? lines : linesOther) : note && words[note]}
      </p>
    </div>
  );
}
