/** Shown once at the top of the library after the update that lets agents publish what they can open, with the switch to stop it. */
import { useEffect, useState } from "react";
import { agentPublishing, agentPublishWords as words, agentSwitchLabel } from "@cadenza/app-state";
import type { AgentPublishing, AgentPublishingHost } from "@cadenza/app-transport/api";
import { ErrorText, SwitchRow, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import "./sharing.css";

export function AgentPublishNotice() {
  const { client } = useServices();
  const [state, setState] = useState<AgentPublishing>();
  useEffect(() => void agentPublishing(client).then(setState), [client]);
  const flip = useAction(async (h: AgentPublishingHost) => {
    const agents_may_publish = !h.agents_may_publish;
    await client.call("share-host-set", { params: { id: h.id }, body: { agents_may_publish } });
    setState((s) => s && { ...s, hosts: s.hosts.map((x) => (x.id === h.id ? { ...x, agents_may_publish } : x)) });
    void agentPublishing(client);
  });
  const seen = useAction(async () => {
    await client.call("agent-publishing-seen");
    setState(undefined);
  });
  // One at a time: OK must not hide a switch that fails to save.
  const busy = flip.busy || seen.busy;
  if (!state?.notice) return null;
  return (
    <section className="share-reqs" aria-labelledby="agent-publish-h">
      <div className="share-req">
        <div className="share-reqs-h">
          <h2 id="agent-publish-h">{words.noticeTitle}</h2>
        </div>
        <p className="share-what">{words.noticeBody}</p>
        {state.hosts.map((h) => (
          <SwitchRow key={h.id} label={agentSwitchLabel(h)} on={h.agents_may_publish} disabled={busy} onToggle={() => void flip.run(h)} />
        ))}
        <ErrorText error={flip.error ?? seen.error} />
        <div>
          <button type="button" className="btn sm" disabled={busy} onClick={() => void seen.run()}>
            {words.noticeOk}
          </button>
        </div>
      </div>
    </section>
  );
}
