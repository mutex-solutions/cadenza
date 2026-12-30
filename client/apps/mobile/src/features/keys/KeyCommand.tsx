/** The command of a request, what the agent added to it, and shut under both where it runs and which file it is. */
import type { SignedRequest } from "@cadenza/app-state/keys/parts";
import { addedText, calledAs, commandOf, wayText } from "@cadenza/app-state/keys/plan";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { CommandText } from "./CommandText";
import { KeyDetails } from "./KeyDetails";
import { Plain } from "./KeyLines";

const words = agentKeys.card;

export function KeyCommand({ request }: { request: SignedRequest }) {
  const added = addedText(request);
  const other = calledAs(request);
  return (
    <>
      <CommandText command={commandOf(request)} testID="key-command" />
      {added ? (
        <>
          <Plain>{words.added}</Plain>
          <CommandText command={added} small testID="key-added" />
        </>
      ) : null}
      <KeyDetails
        items={[
          [words.folder, request.folder],
          [words.program, request.program],
          [request.fields.length > 1 ? words.way.keys : words.way.key, wayText(request)],
        ]}
        note={other && `${words.otherProgram} ${other}`}
        open={!!other}
      />
    </>
  );
}
