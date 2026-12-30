/** One computer: whether its agents may ask, and the eight words. The only buttons that allow, block or remove one. */
import { useState } from "react";
import { KeyComputers, type KeyComputer as Computer } from "@cadenza/app-state/keys/computers";
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Button, ErrorText, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { CommandLine } from "./KeyCommand.tsx";
import { KeyChanged } from "./KeyChanged.tsx";
import { PlainHead } from "./KeyHead.tsx";
import { useWatched } from "./useWatched.ts";

const words = agentKeys.computers;

/**
 * The words stay the ones the person began to compare, whatever the server says meanwhile, also that the computer is
 * gone: those are what is kept. begins: the computer to compare, once it is there. end: the person is done with it.
 */
function useBegun(begins: Computer | undefined) {
  const [begun, setBegun] = useState(begins);
  if (!begun && begins) setBegun(begins);
  return { begun: begun ?? begins, end: () => setBegun(undefined) };
}

/** onGone: it was removed, here or elsewhere. */
export function KeyComputer({ machine, tools, onGone }: { machine: string; tools: KeyParts; onGone: () => void }) {
  const { client } = useServices();
  const [list, { computers, busy, error, failed }] = useWatched(() => new KeyComputers(client, tools));
  const [step, setStep] = useState<"compare" | "remove">();
  const c = computers?.find((one) => one.machine === machine);
  const compares = !!c?.words.length && step !== "remove" && (step === "compare" || c.state === "new");
  const { begun, end } = useBegun(compares ? c : undefined);
  const done = () => {
    end();
    setStep(undefined);
  };
  if (begun) return <EightWords computer={begun} list={list} busy={busy} failed={failed} onDone={done} />;
  if (!computers) return <ErrorText error={error} onRetry={() => void list.load()} />;
  if (!c) return <p className="set-hint">{words.gone}</p>;
  if (step === "remove")
    return (
      <Card above={words.sure} title={c.name} below={words.sureText} error={failed}>
        <div className="btn-row">
          <Button onClick={done}>{words.keep}</Button>
          <Button variant="danger" busy={busy} onClick={() => void list.remove(c).then(() => !list.getState().failed && onGone())}>
            {words.remove}
          </Button>
        </div>
      </Card>
    );
  const { above, below } = words.state[c.state];
  const remove = <Button onClick={() => setStep("remove")}>{words.remove}</Button>;
  if (!c.words.length)
    return (
      <Card above={above} title={c.name} below={c.why === "update" ? words.update : words.unchecked} error={failed}>
        <div className="btn-row">{remove}</div>
      </Card>
    );
  const compare = !c.compared && c.state !== "nomatch" && (
    <div className="key-give">
      {c.changed ? <KeyChanged computer={c.name} /> : <p>{agentKeys.veiled.first}</p>}
      <Button variant={c.changed ? undefined : "pri"} onClick={() => setStep("compare")}>
        {agentKeys.veiled.compare}
      </Button>
    </div>
  );
  return (
    <Card above={above} title={c.name} below={below} error={failed}>
      {compare}
      {c.state === "nomatch" && <p className="key-after">{words.really}</p>}
      <div className="btn-row">
        {c.state === "allowed" && (
          <Button busy={busy} onClick={() => void list.block(c)}>
            {words.block}
          </Button>
        )}
        {remove}
        {c.state === "nomatch" && <Button onClick={() => setStep("compare")}>{words.compareAgain}</Button>}
        {c.state === "blocked" && c.compared && (
          <Button busy={busy} onClick={() => void list.allowAgain(c)}>
            {words.allowAgain}
          </Button>
        )}
      </div>
      {c.state === "allowed" && <p className="key-after">{words.both}</p>}
    </Card>
  );
}

/** The eight words of a request's computer, in the place of the request. onDone: compared, or left. */
export function CompareFor({ machine, tools, onDone }: { machine: string; tools: KeyParts; onDone: () => void }) {
  const { client } = useServices();
  const [list, { computers, busy, error, failed }] = useWatched(() => new KeyComputers(client, tools));
  const c = computers?.find((one) => one.machine === machine);
  const { begun } = useBegun(c?.words.length ? c : undefined);
  if (begun) return <EightWords computer={begun} list={list} busy={busy} failed={failed} onDone={onDone} />;
  if (!computers) return <ErrorText error={error} onRetry={() => void list.load()} />;
  return <p className="set-hint">{c ? (c.why === "update" ? words.update : words.unchecked) : words.gone}</p>;
}

function EightWords(props: { computer: Computer; list: KeyComputers; busy: boolean; failed: unknown; onDone: () => void }) {
  const { computer: c, list, busy, failed, onDone } = props;
  const allows = c.state === "new" || c.state === "nomatch";
  const answer = (say: (computer: Computer) => Promise<void>) => void say(c).then(() => !list.getState().failed && onDone());
  return (
    <Card
      above={allows ? words.state.new.above : words.compareOf}
      title={c.name}
      below={allows ? words.state.new.below : undefined}
      error={failed}
    >
      <section className="key-use key-once">
        <h3>{words.own(c.name)}</h3>
        <CommandLine text={words.status} />
      </section>
      <section className="key-eight">
        <h3>{words.same}</h3>
        <ol>
          {c.words.map((word, i) => (
            <li key={i}>
              <small aria-hidden="true">{i + 1}</small>
              {word}
            </li>
          ))}
        </ol>
        <p>{words.once}</p>
      </section>
      <div className="key-reads">
        <p>
          <Icon name="eye" size={18} />
          <span>{words.different}</span>
        </p>
      </div>
      {c.state === "allowed" && <p className="key-after">{words.beforeDiffer(c.name)}</p>}
      <div className="btn-row key-send">
        <Button busy={busy} onClick={() => answer(list.nomatch)}>
          {words.differ}
        </Button>
        <Button variant="pri" busy={busy} onClick={() => answer(list.match)}>
          {allows ? words.matchAllow : words.match}
        </Button>
      </div>
    </Card>
  );
}

function Card(props: { above: string; title: string; below?: string; error: unknown; children: React.ReactNode }) {
  return (
    <article className="key-card" aria-label={words.label}>
      <PlainHead above={props.above} title={props.title} below={props.below} />
      <ErrorText error={props.error} />
      {props.children}
    </article>
  );
}
