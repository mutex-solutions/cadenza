/** The two lists of requests: what is in use now, and every one. */
import { inUseRows, requestRows } from "@cadenza/app-state/keys/receipt";
import { KeyRequests } from "@cadenza/app-state/keys/requests";
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { KeyRows } from "./KeyRows.tsx";
import { useNow } from "./useNow.ts";
import { useWatched } from "./useWatched.ts";

export function KeyLists({ tab, tools }: { tab: "use" | "requests"; tools: KeyParts }) {
  const { client } = useServices();
  const [list, { rows, error, failed, stopping }] = useWatched(() => new KeyRequests(client, tools));
  const now = useNow();
  const use = tab === "use";
  const shown = rows && (use ? inUseRows(rows) : requestRows(rows));
  return (
    <>
      <ErrorText error={failed ?? error} onRetry={failed ? undefined : () => void list.load()} />
      {shown?.length === 0 && <p className="set-hint">{use ? agentKeys.emptyUse : agentKeys.emptyRequests}</p>}
      {!!shown?.length && <KeyRows rows={shown} now={now} use={use} stopping={stopping} onStop={(id) => void list.stop(id)} />}
    </>
  );
}
