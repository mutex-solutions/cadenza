/** The part both tabs of Share have: the field for people, those you gave to lately, the choices in force, and Send. */
import { useRef, type ReactNode } from "react";
import { sendLabel } from "@cadenza/app-state";
import { ErrorText } from "@cadenza/ui-web";
import { Lately } from "./Lately.tsx";
import { PeopleField } from "./PeopleField.tsx";
import type { useSending } from "./useSending.ts";

export function PeopleForm({
  sending: { people, busy, submit, nobody, press, sent, failed },
  label,
  tell,
  lately,
  limit,
  verb,
  disabled,
  beside,
  children,
}: {
  sending: ReturnType<typeof useSending>;
  /** What the field takes, for a screen reader. */
  label: string;
  /** They are told about a page instead of getting a copy. */
  tell?: boolean;
  /** Offer the people on this server you gave something to before. */
  lately: boolean;
  /** Said before sending when not everybody can be reached now. */
  limit?: string;
  /** What the button says instead, when it does more than send. */
  verb?: string;
  disabled?: boolean;
  /** Another button beside Send. */
  beside?: ReactNode;
  /** The choices in force. */
  children?: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  return (
    <form className="share-give" onSubmit={(e) => void submit(e)}>
      <PeopleField people={people} label={label} tell={tell} input={input} />
      {lately && <Lately people={people} input={input} />}
      <p className="share-line" role="status">
        {limit}
      </p>
      {children}
      <div className="share-two" data-long={verb ? "" : undefined}>
        <button
          type="submit"
          className="btn pri"
          disabled={busy || disabled || nobody}
          // The keyboard stays in the form when the button goes grey.
          onClick={(e) => !e.detail && input.current?.focus()}
        >
          {busy ? "Sending…" : (verb ?? sendLabel(people.count()))}
        </button>
        {beside}
      </div>
      <p className="note" role="status">
        {sent}
      </p>
      <ErrorText key={press} error={failed} />
    </form>
  );
}
