/** The command of a request, whole and as large as fits, and closed under it where it runs and which file it is. */
import type { ReactNode } from "react";
import { addedText, calledAs, commandOf, wayText } from "@cadenza/app-state/keys/plan";
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Icon } from "@cadenza/ui-web";

/** A line breaks at a space or after a /, and inside a flag only when it is longer than the whole line. */
function pieces(line: string): ReactNode {
  return line
    .split(/( )/)
    .map((word, i) => (word === " " ? word : word.split(/(?<=[^./]\/)(?=[^/]{2})/).map((bit, j) => <i key={`${i}.${j}`}>{bit}</i>)));
}

export function CommandLine({ text }: { text: string }) {
  const lines = text.split("\n");
  const longest = Math.max(...lines.map((line) => line.length));
  const long = lines.length > 4 || text.length > 240;
  return (
    <code className={`key-cmd${long ? " long" : ""}`} style={{ "--n": longest } as React.CSSProperties}>
      {lines.map((line, i) => (
        <span key={i}>
          {pieces(line)}
          {i < lines.length - 1 && "\n"}
        </span>
      ))}
    </code>
  );
}

/** Where a command runs and which file it is. */
function KeyDetails({ request }: { request: SignedRequest }) {
  const { card } = agentKeys;
  const other = calledAs(request);
  const rows = [
    [card.folder, request.folder],
    [card.program, request.program],
    [request.fields.length > 1 ? card.way.keys : card.way.key, wayText(request)],
  ] as const;
  return (
    <details className="key-more" open={!!other || undefined}>
      <summary>
        <Icon name="chev" size={14} />
        {card.details}
      </summary>
      <dl>
        {rows.map(([name, value]) => (
          <div key={name}>
            <dt>{name}</dt>
            <dd>{pieces(value)}</dd>
          </div>
        ))}
      </dl>
      {other && (
        <p className="key-odd">
          {card.otherProgram} <code>{other}</code>
        </p>
      )}
    </details>
  );
}

/** The command, and under it what the agent added to it: both are what the person agrees to. */
export function KeyCommand({ label, request }: { label: string; request: SignedRequest }) {
  const added = addedText(request);
  return (
    <section className="key-use key-once">
      <h3>{label}</h3>
      <CommandLine text={commandOf(request)} />
      {added && (
        <div className="key-added">
          <h3>{agentKeys.card.added}</h3>
          <CommandLine text={added} />
        </div>
      )}
      <KeyDetails request={request} />
    </section>
  );
}
