// What a row of the library says, at the same places on every row: its title and time; from whom, what it is and who can
// see it; and what waits.
import type { ReactNode } from "react";
import type { RowFacts } from "@cadenza/app-state";
import { StartIcon } from "@cadenza/ui-web";

const WAIT_ICONS = { needs: "needs", key: "key", share: "send", users: "people", check: "check", pen: "pencil" } as const;

export function TitleLine({ children, when }: { children: ReactNode; when: string }) {
  return (
    <span className="top">
      <span className="ttl">{children}</span>
      <span className="when" aria-hidden="true">
        {when}
      </span>
    </span>
  );
}

/** The mark beside an agent's or a person's name, the same in headings and rows. */
export function Mark({ of }: { of: Pick<RowFacts["from"], "mark" | "agent"> }) {
  return <i className={of.agent ? "mark" : `mark ${of.mark}`} data-agent={of.agent} aria-hidden="true" />;
}

function Wait({ wait, compact }: { wait: NonNullable<RowFacts["wait"]>; compact: boolean }) {
  const { icon } = wait;
  return (
    <span className={`wait ${wait.tone}`} title={wait.text}>
      {icon === "dot" ? <i className="new-dot" /> : icon && <StartIcon name={WAIT_ICONS[icon]} size={14} />}
      <span>{compact || wait.tone === "need" ? wait.short : wait.text}</span>
    </span>
  );
}

/** What fits beside the type in the sidebar. */
const FITS = 12;

/** In the sidebar a short state stands beside the type; what asks something of you has a line of its own, as all do elsewhere. */
export function FactLines({ facts, compact }: { facts: RowFacts; compact: boolean }) {
  const { from, see, wait } = facts;
  const inline = compact && !(wait && (wait.tone === "need" || wait.short.length > FITS));
  return (
    <>
      <span className="facts" aria-hidden="true">
        <span className="from" title={from.tip}>
          <Mark of={from} />
          <span>{from.name}</span>
        </span>
        <span className="type" title={facts.type}>
          {facts.type}
        </span>
        <span className="fl">
          {inline
            ? wait && <Wait wait={wait} compact />
            : // The last leaves first from a line that is full: they are laid out from the end.
              !compact && facts.details.toReversed().map((d) => <span key={d} className="det">{`· ${d}`}</span>)}
        </span>
        {see && (
          <span className="see" title={see.tip}>
            <span className="ws">
              {see.words.map((w, i) => (
                <span key={w}>{i ? `· ${w}` : w}</span>
              ))}
            </span>
            <StartIcon name={see.icon} size={16} />
          </span>
        )}
      </span>
      {!inline && (wait || (!compact && facts.also)) && (
        <span className="meta" aria-hidden="true">
          {wait && <Wait wait={wait} compact={compact} />}
          {!compact && facts.also && <span>{facts.also}</span>}
        </span>
      )}
    </>
  );
}
