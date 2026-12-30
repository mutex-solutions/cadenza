/** Settings → Keys for agents. Loaded only for a source that offers it, with its words and the sealing. */
import { useEffect, useState } from "react";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { Icon, Segmented } from "@cadenza/ui-web";
import { onKeysPage } from "../../app/keysPage.ts";
import { Link, navigate } from "../../app/router.tsx";
import { KeyComputer } from "./KeyComputer.tsx";
import { KeyComputerList } from "./KeyComputerList.tsx";
import { KeyLists } from "./KeyLists.tsx";
import { KeyRequest } from "./KeyRequest.tsx";
import { ownPageOnly } from "./ownPage.ts";
import { placeOf, tabPath, type KeyTab } from "./places.ts";
import { webKeys } from "./tools.ts";
import "./keys.css";

export const title: string = agentKeys.title;
export const hint: string = agentKeys.hint;

const TABS = (["use", "requests", "computers"] as const).map((value) => ({ value, label: agentKeys.tabs[value] }));

/** part: what follows in the address: a list, a request or a computer. */
export function KeySettings({ part }: { part?: string }) {
  const { tab, request, machine } = placeOf(part);
  const [own] = useState(onKeysPage);
  useEffect(() => ownPageOnly(own), [own]);
  if (!own) return null;
  return (
    <section className="set-section keys" aria-label={agentKeys.title}>
      <Segmented label={agentKeys.show} options={TABS} value={tab} onChange={(to: KeyTab) => navigate(tabPath(to))} />
      {(request || machine) && (
        <Link to={tabPath(tab)} className="linkbtn key-all">
          <Icon name="back" size={16} />
          {agentKeys.toAll[tab]}
        </Link>
      )}
      {request ? (
        <KeyRequest key={request} id={request} tools={webKeys} />
      ) : machine ? (
        <KeyComputer key={machine} machine={machine} tools={webKeys} onGone={() => navigate(tabPath("computers"), { replace: true })} />
      ) : tab === "computers" ? (
        <KeyComputerList tools={webKeys} />
      ) : (
        <KeyLists key={tab} tab={tab} tools={webKeys} />
      )}
    </section>
  );
}
