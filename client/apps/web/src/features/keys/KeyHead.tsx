/** The top of every card about keys: who, on which computer, and the site or the name as the largest thing. */
import type { ReactNode } from "react";
import type { KeyTitle } from "@cadenza/app-state/keys/plan";
import type { KeyLine } from "@cadenza/app-state/keys/receipt";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Link } from "../../app/router.tsx";
import { computerPath } from "./places.ts";

/** A name breaks after its _ and an address before its dots, never inside a word. */
export function broken(text: string): ReactNode {
  return text.split(/(?<=_)|(?=\.)/).map((piece, i) => [i > 0 && <wbr key={i} />, piece]);
}

/** How many letters have to fit on one line; the style makes them smaller until they do. */
export const letters = (text: string) => ({ "--n": Array.from(text).length }) as React.CSSProperties;

export function KeyHead({
  above,
  machine,
  title,
  computer,
  below,
  by,
}: {
  above: KeyLine;
  machine: string;
  title: KeyTitle;
  computer: string;
  below?: string;
  by?: KeyLine;
}) {
  return (
    <header className="key-head">
      <ByLine line={above} machine={machine} />
      <h2 style={letters(title.text)}>
        {title.before && <small>{broken(title.before)}</small>}
        {broken(title.text)}
      </h2>
      {title.unusual && <p className="key-odd">{agentKeys.card.unusual}</p>}
      {title.long && <p className="key-odd">{agentKeys.card.long}</p>}
      {title.local && <p>{agentKeys.card.local(computer)}</p>}
      {below && <p>{below}</p>}
      {by && <ByLine line={by} machine={machine} />}
    </header>
  );
}

function ByLine({ line, machine }: { line: KeyLine; machine: string }) {
  return (
    <p>
      {line.before}
      {line.computer && (
        <Link to={computerPath(machine)} className="key-pc">
          {line.computer}
        </Link>
      )}
      {line.after}
    </p>
  );
}

/** The top of a card that is about a computer. */
export function PlainHead({ above, title, below }: { above: string; title: string; below?: string }) {
  return (
    <header className="key-head">
      <p>{above}</p>
      <h2 style={letters(title)}>{title}</h2>
      {below && <p>{below}</p>}
    </header>
  );
}

export function AgentSays({ why }: { why: string }) {
  return (
    <section className="key-says">
      <h3>{agentKeys.card.says}</h3>
      <p>
        “<bdi>{why}</bdi>”
      </p>
    </section>
  );
}
