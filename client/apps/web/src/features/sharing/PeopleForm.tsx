/** The part both tabs of Share have: the field for people, whom it offers, the choices in force, your @name, and Send. */
import { useRef, type ReactElement, type ReactNode } from "react";
import { sendLabel, TELL_PEOPLE } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { SenderLine } from "./SenderLine.tsx";
import { Lately } from "./Lately.tsx";
import { ActionError } from "./original/ActionError.tsx";
import { PeopleField } from "./PeopleField.tsx";
import { useSendOffers } from "./useSendOffers.ts";
import type { useSending } from "./useSending.ts";

export function PeopleForm({
  sending,
  here,
  choice,
  tell,
  reserve,
  server,
  lately,
  limit,
  hint,
  wrong,
  verb,
  disabled,
  beside,
  children,
}: {
  sending: ReturnType<typeof useSending>;
  /** The address of this source. */
  here: string;
  /** There are several sources it can go through. */
  choice?: boolean;
  /** They are told about a page instead of getting a copy. */
  tell?: boolean;
  /** Keep Change and Copy mounted even when the destination says it can't tell people. */
  reserve?: ReactElement | "unavailable";
  server?: string;
  /** Offer the people on this server you gave something to before. */
  lately: boolean;
  /** Said before sending when not everybody can be reached now. */
  limit?: ReactNode;
  /** Said quietly after it. */
  hint?: string;
  /** What is said is wrong with the people in the field, who stand in the way of sending. */
  wrong?: boolean;
  /** What the button says instead, when it does more than send. */
  verb?: string;
  disabled?: boolean;
  /** Another button beside Send. */
  beside?: ReactNode;
  /** The choices in force. */
  children?: ReactNode;
}) {
  const input = useRef<HTMLInputElement>(null);
  const { people, line, host, busy, nobody, press, sent, failed, failedInBox } = sending;
  const { offers, submit } = useSendOffers(sending, choice ? here : undefined);
  return (
    <form className="share-give" onSubmit={(e) => (reserve ? e.preventDefault() : void submit(e))}>
      {reserve === "unavailable" ? null : reserve ? (
        <div className="people share-space" aria-hidden="true">
          <span className="people-hint">{TELL_PEOPLE}</span>
          <div className="field" />
        </div>
      ) : (
        <>
          <PeopleField
            people={people}
            on={sending.on}
            label={tell ? S.names.tell : S.names.recipient}
            tell={tell}
            input={input}
            offers={offers}
            wrong={wrong}
          />
          {offers.list || (lately && <Lately people={people} input={input} />)}
          <p className="share-line" role="status" data-wrong={wrong ? "" : undefined}>
            {limit}
            {hint && <small>{hint}</small>}
          </p>
        </>
      )}
      {children}
      {/* Before the button that makes the name live. */}
      {reserve !== "unavailable" && (
        <SenderLine key={host} line={reserve ? undefined : line} host={host} here={here} server={server}>
          {reserve}
        </SenderLine>
      )}
      <div className="share-two" data-long={verb ? "" : undefined}>
        {reserve === "unavailable" ? null : reserve ? (
          <span aria-hidden="true" className="btn share-space">
            {verb ?? sendLabel(0)}
          </span>
        ) : (
          <button
            type="submit"
            className="btn pri"
            disabled={busy || disabled || nobody}
            // The keyboard stays in the form when the button goes grey.
            onClick={(e) => !e.detail && input.current?.focus()}
          >
            {busy ? "Sending…" : (verb ?? sendLabel(people.count()))}
          </button>
        )}
        {beside}
      </div>
      <p className="note" role="status">
        {sent}
      </p>
      {failed && (
        <div className={failedInBox ? "sr-only" : undefined}>
          <ActionError key={press} error={failed} />
        </div>
      )}
    </form>
  );
}
