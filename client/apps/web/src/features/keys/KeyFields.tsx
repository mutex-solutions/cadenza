/** The form of a request that waits: its fields, Refuse and Give. */
import { useLayoutEffect, useRef, useState, type KeyboardEvent } from "react";
import type { CardView, RequestCard } from "@cadenza/app-state/keys/card";
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { calledOf, isCode, isOneKey, isPasskey, labelOf, placeOf, siteHost } from "@cadenza/app-state/keys/plan";
import { timeText } from "@cadenza/app-state/keys/times";
import { agentKeys, giveText } from "@cadenza/strings/agentKeys";
import { Button } from "@cadenza/ui-web";
import { useCopy } from "../../app/useCopy.ts";
import { KeyField } from "./KeyField.tsx";

const words = agentKeys.card;

export function KeyFields({ request, view, card, end }: { end: string; request: SignedRequest; view: CardView; card: RequestCard }) {
  const form = useRef<HTMLFormElement>(null);
  const sending = view.step === "sending";
  const fill = request.method === "fill";
  const code = isCode(request);
  const passkey = isPasskey(request);
  const inputs = () => [...(form.current?.querySelectorAll("input") ?? [])];

  /** From a field to the next one; from the last to the button, or to the first field that still misses something. */
  const onward = (from: HTMLInputElement) => {
    const all = inputs();
    const missing = all[request.fields.findIndex((_, i) => !view.filled[i] || view.notes[i])];
    const next = all[all.indexOf(from) + 1] ?? (view.ready ? form.current?.querySelector<HTMLElement>(".key-send .pri") : missing);
    next?.focus();
  };
  /** Enter gives nothing. Held down it goes one step only, and doesn't press the button it came to. */
  const onKeyDown = (e: KeyboardEvent) => {
    if (e.key !== "Enter" || e.nativeEvent.isComposing) return;
    const field = e.target instanceof HTMLInputElement ? e.target : undefined;
    if (field || e.repeat) e.preventDefault();
    if (field && !e.repeat) onward(field);
  };
  return (
    // eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions -- it hears what its fields and buttons don't take
    <form
      ref={form}
      className="key-give"
      aria-label={words.label[code ? "code" : fill ? "signIn" : isOneKey(request) ? "key" : "keys"]}
      onKeyDown={onKeyDown}
      onSubmit={(e) => {
        // Only a password manager sends the form. The person has yet to press the button.
        e.preventDefault();
        const field = inputs().find((input) => input === document.activeElement);
        if (field) onward(field);
      }}
    >
      {fill && !passkey && !sending && <SearchLine host={siteHost(request.site)} code={code} />}
      {/* Gone the moment they are given: a browser has nothing left to offer to save. */}
      {!sending &&
        !passkey &&
        request.fields.map((field, i) => (
          <KeyField
            key={i}
            index={i}
            field={field}
            label={isOneKey(request) ? words.key : labelOf(field)}
            called={calledOf(field)}
            hint={code ? words.before(timeText(request.deadline, view.now)) : undefined}
            place={placeOf(request, field)}
            filled={!!view.filled[i]}
            emptied={view.emptied}
            note={view.notes[i]}
            alone={isOneKey(request)}
            onText={(text) => card.type(i, text)}
          />
        ))}
      {view.note && (
        <p className="key-note" role="status">
          {words.notes[view.note]}
        </p>
      )}
      <div className="btn-row key-send">
        <Button onClick={() => void card.refuse()} disabled={sending} busy={view.busy}>
          {words.refuse}
        </Button>
        <Button variant="pri" disabled={!sending && !view.ready} busy={sending} onClick={() => void card.send()}>
          {giveText(request, view.pick, passkey, end)}
        </Button>
      </div>
    </form>
  );
}

/** The width of a letter, at most, as a part of its size: also in a font whose letters are all as wide. */
const LETTER = 0.61;

/**
 * Managers offer entries by the address of the page they are on, and that is Cadenza's: the person has to search. The
 * host stands in the sentence if it fits on one line. It is whole at the top of the card, and Copy takes all of it.
 */
function SearchLine({ host, code }: { host: string; code: boolean }) {
  const box = useRef<HTMLDivElement>(null);
  const line = useRef<HTMLParagraphElement>(null);
  const { copied, presses, copy } = useCopy(host, line);
  const [fits, setFits] = useState(true);
  useLayoutEffect(() => {
    const p = line.current;
    if (!p || !box.current) return;
    const look = () => {
      const style = getComputedStyle(p);
      const room = (style.display === "inline" ? box.current : p)?.clientWidth;
      setFits(!room || (host.length + 1) * LETTER * parseFloat(style.fontSize) <= room);
    };
    look();
    if (typeof ResizeObserver !== "function") return;
    const watch = new ResizeObserver(look);
    watch.observe(box.current);
    return () => watch.disconnect();
  }, [host]);
  return (
    <div ref={box} className="key-find">
      <p ref={line} className="key-hint">
        {words.search(code)}
        {fits ? <span className="nw">{host}.</span> : `${words.thisAddress}.`}
      </p>
      <Button small aria-label={copied ? undefined : words.copySite} onClick={() => void copy()}>
        {copied ? words.copied : words.copy}
      </Button>
      <span key={presses} className="sr-only" role="status">
        {copied && words.copied}
      </span>
    </div>
  );
}
