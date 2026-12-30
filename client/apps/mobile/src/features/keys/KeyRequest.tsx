/** One request: its card while it waits, and from then on what became of it. */
import { agentKeys } from "@cadenza/strings/agentKeys";
import { errorText } from "../../context";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { KeyCard } from "./KeyCard";
import { KeyReceipt } from "./KeyReceipt";
import { KeyVeiled } from "./KeyVeiled";
import { useRequestCard } from "./useRequestCard";

/** onTight: told while the card needs the room of the page's title. */
export function KeyRequest(props: {
  id: string;
  onComputer: (machine: string, compare: boolean) => void;
  onTight?: (tight: boolean) => void;
}) {
  const { view, card } = useRequestCard(props.id);
  const { known, step, busy, error } = view;
  if (step === "gone") return <Note>{agentKeys.gone}</Note>;
  if (!known)
    return error ? (
      <>
        <Note tone="error">{errorText(error)}</Note>
        <LinkButton label={agentKeys.tryAgain} onPress={() => void card?.open()} />
      </>
    ) : null;
  const { row, request } = known;
  const onStop = () => void card?.stop();
  if (!request)
    return (
      <KeyVeiled
        {...{ known, busy, error, onStop }}
        onRefuse={() => void card?.refuse()}
        onCompare={() => props.onComputer(row.machine, true)}
      />
    );
  const onComputer = () => props.onComputer(row.machine, false);
  if (step === "closed" && row.state !== "waiting") return <KeyReceipt {...{ known, request, busy, error, onStop, onComputer }} />;
  return <KeyCard {...{ view, request, card, onComputer }} onTight={props.onTight} computer={known.computer} />;
}
