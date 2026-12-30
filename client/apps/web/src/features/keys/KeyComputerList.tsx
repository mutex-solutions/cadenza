/** The computers that may ask, or want to. */
import { computerState, KeyComputers } from "@cadenza/app-state/keys/computers";
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useServices } from "../../app/services.tsx";
import { CommandLine } from "./KeyCommand.tsx";
import { letters } from "./KeyHead.tsx";
import { computerPath } from "./places.ts";
import { useWatched } from "./useWatched.ts";

const words = agentKeys.computers;

export function KeyComputerList({ tools }: { tools: KeyParts }) {
  const { client } = useServices();
  const [list, { computers, error }] = useWatched(() => new KeyComputers(client, tools));
  return (
    <>
      <ErrorText error={error} onRetry={() => void list.load()} />
      {computers?.length === 0 && (
        <section className="key-card">
          <p>{words.none}</p>
          <section className="key-use key-once">
            <h3>{words.terminal}</h3>
            <CommandLine text={words.pair} />
          </section>
        </section>
      )}
      {!!computers?.length && (
        <ul className="key-rows">
          {computers.map((c) => (
            <li key={c.machine}>
              <Link to={computerPath(c.machine)} className="key-open">
                <span className={`key-ic${c.state === "new" ? " t" : ""}`}>
                  <Icon name="machine" size={18} />
                </span>
                <span className="key-tx">
                  <b style={letters(c.name)}>{c.name}</b>
                  <small className={c.state === "new" ? "hot" : undefined}>{computerState(c)}</small>
                </span>
                <Icon name="chev" size={18} />
              </Link>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
