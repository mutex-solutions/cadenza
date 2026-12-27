/**
 * The people a field offers while you type, for any field that takes a person: put `input` on it, ask `onKey` first
 * about a key, and show `list` under it. Nobody is chosen before you say so, so Enter sends what is typed.
 */
import { composing } from "@cadenza/ui-web";
import { useEffect, useId, useMemo, useRef, useState, useSyncExternalStore, type KeyboardEvent, type RefObject } from "react";
import { initials, offerLine, PeopleOffers, unchosenPeople, type PersonBox } from "@cadenza/app-state";
import type { FoundPerson } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { inView, sendButton } from "../../app/inView.ts";
import { useServices } from "../../app/services.tsx";
import "./names.css";

function useOfferedPeople(offers: PeopleOffers, chosen?: readonly PersonBox[]) {
  const { people: found } = useSyncExternalStore(offers.subscribe, offers.getState);
  return useMemo(
    () =>
      unchosenPeople(
        found,
        chosen?.map((b) => b.name),
      ),
    [chosen, found],
  );
}

export function useOffers({
  typed,
  on,
  onlyKnown,
  chosen,
  server,
  onPick,
}: {
  typed: string;
  chosen?: readonly PersonBox[];
  /** Off when another source sends: the people there aren't known here. */
  on: boolean;
  /** The server offers only people you know, which the list then says. */
  onlyKnown: boolean;
  /** Named in each row when there are several places to send through. */
  server?: string;
  /** Called with "@name". */
  onPick: (name: string) => void;
}) {
  const { client } = useServices();
  const [offers] = useState(() => new PeopleOffers(client));
  const people = useOfferedPeople(offers, chosen);
  const [at, setAt] = useState<number>();
  const id = useId();
  const list = useRef<HTMLUListElement>(null);
  const open = on && people.length > 0;
  useEffect(() => setAt(undefined), [people]);
  useEffect(() => () => offers.close(), [offers, on]);
  useInSight(list, open, people, at);
  const leave = useLeave(open, () => offers.close());
  const pick = (p: FoundPerson) => {
    offers.close();
    onPick(`@${p.handle}`);
  };
  /** True when the list took the key. */
  const onKey = (e: KeyboardEvent): boolean => {
    if (!open || composing(e.nativeEvent)) return false;
    const n = people.length;
    const current = at === undefined ? undefined : people[at];
    if (e.key === "ArrowDown") setAt(at === undefined ? 0 : (at + 1) % n);
    else if (e.key === "ArrowUp") setAt(at === undefined ? n - 1 : (at + n - 1) % n);
    else if (e.key === "Escape") offers.close();
    else if (e.key === "Enter" && current) pick(current);
    else return false;
    e.preventDefault();
    // Escape closes the list, not the dialog around it.
    e.stopPropagation();
    return true;
  };
  return {
    input: {
      role: "combobox",
      "aria-autocomplete": "list",
      "aria-expanded": open,
      "aria-controls": open ? id : undefined,
      "aria-activedescendant": open && at !== undefined ? `${id}-${at}` : undefined,
      onFocus: () => on && offers.ask(typed),
      onBlur: leave,
    } as const,
    onKey,
    /** What is typed now. */
    ask: (text: string) => {
      // Somebody chosen for the old text is not who the new one means.
      setAt(undefined);
      if (on) offers.ask(text);
    },
    close: () => offers.close(),
    list: open && <Offers ref={list} id={id} people={people} at={at} server={server} onlyKnown={onlyKnown} onPick={pick} />,
  };
}

/** Keeps the list, and the row the keys are on, where you can see them. */
function useInSight(list: RefObject<HTMLUListElement | null>, open: boolean, people: readonly FoundPerson[], at: number | undefined) {
  useEffect(() => {
    if (at !== undefined) list.current?.children[at]?.scrollIntoView?.({ block: "nearest" });
  }, [list, at]);
  // The field is often the last thing in a sheet, where its list would open below the edge. The field comes last, so
  // it stays in sight when not all fit; Send, which the list pushes down, comes first.
  useEffect(() => {
    if (!open) return;
    const field = document.activeElement;
    inView(sendButton(field), list.current, field);
  }, [list, open, people]);
}

/**
 * What to do when the field loses its focus. A press beside it takes the focus before it is a click: the list goes after
 * it, or what it pushed down would move away from under the pointer.
 */
function useLeave(open: boolean, close: () => void): () => void {
  const pressing = useRef(false);
  useEffect(() => {
    if (!open) return;
    const down = () => void (pressing.current = true);
    const up = () => void (pressing.current = false);
    document.addEventListener("pointerdown", down, true);
    document.addEventListener("pointerup", up, true);
    document.addEventListener("pointercancel", up, true);
    return () => {
      document.removeEventListener("pointerdown", down, true);
      document.removeEventListener("pointerup", up, true);
      document.removeEventListener("pointercancel", up, true);
      pressing.current = false;
    };
  }, [open]);
  return () => {
    if (!pressing.current) return close();
    const after = () => setTimeout(close);
    document.addEventListener("pointerup", after, { once: true });
    document.addEventListener("pointercancel", after, { once: true });
  };
}

function Offers(props: {
  ref: RefObject<HTMLUListElement | null>;
  id: string;
  people: readonly FoundPerson[];
  at: number | undefined;
  server: string | undefined;
  onlyKnown: boolean;
  onPick: (p: FoundPerson) => void;
}) {
  const { id, at, onPick } = props;
  return (
    <>
      <ul ref={props.ref} id={id} className="offers" role="listbox" aria-label="People">
        {props.people.map((p, i) => (
          // eslint-disable-next-line jsx-a11y/click-events-have-key-events -- the field has the focus and its keys choose
          <li
            key={p.id}
            id={`${id}-${i}`}
            role="option"
            aria-selected={i === at}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => onPick(p)}
          >
            <span className="offer-badge" aria-hidden="true">
              {initials(p.name || p.handle)}
            </span>
            <span>
              {/* A display name can be any length; the @name says who it is, so that one is never cut. */}
              {p.name && <span className="offer-name">{p.name}</span>}
              {p.name ? <small>{offerLine(p, props.server)}</small> : offerLine(p, props.server)}
            </span>
          </li>
        ))}
      </ul>
      {props.onlyKnown && <p className="offers-note">{S.names.known}</p>}
    </>
  );
}
