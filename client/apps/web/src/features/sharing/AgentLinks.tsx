/** Settings → Sharing: every public link an agent made, who made it and where, each with Remove link. */
import { useCallback, useEffect, useState } from "react";
import { agentLinkLine, agentLinks, agentPublishWords as words, removeAgentLinkAsk } from "@cadenza/app-state";
import type { Machine, SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { Confirm, ErrorText } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function AgentLinks({ hosts, onChanged }: { hosts?: ShareHost[]; onChanged: () => void }) {
  const { client } = useServices();
  const [links, setLinks] = useState<SentCopy[] | null>(null);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [error, setError] = useState<unknown>(null);
  const [asking, setAsking] = useState<SentCopy | null>(null);
  const load = useCallback(() => {
    setError(null);
    agentLinks(client).then(setLinks, (e: unknown) => setError(e));
  }, [client]);
  // The hosts are read again after a change anywhere in Settings → Sharing, such as a link removed under its place.
  useEffect(load, [load, hosts]);
  useEffect(() => {
    client.call("machines").then(
      (r) => setMachines(r.machines),
      () => undefined,
    );
  }, [client]);
  return (
    <>
      <h3 className="set-lbl" id="set-agent-links">
        {words.linksTitle}
      </h3>
      {links?.length === 0 && <p className="set-hint">{words.linksNone}</p>}
      {links && links.length > 0 && (
        <ul className="set-cells" aria-labelledby="set-agent-links">
          {links.map((c) => (
            <li key={c.id} className="set-cell">
              <span className="set-tx">
                <span className="set-ink">{c.title}</span>
                <small>{agentLinkLine(c, machines)}</small>
                {c.link && (
                  <small className="mono">
                    <a href={c.link} target="_blank" rel="noopener noreferrer">
                      {c.link}
                    </a>
                  </small>
                )}
              </span>
              <button type="button" className="set-link bad" aria-label={`Remove the link to ${c.title}`} onClick={() => setAsking(c)}>
                {words.linkRemove}
              </button>
            </li>
          ))}
        </ul>
      )}
      <ErrorText error={error} onRetry={load} />
      {asking && (
        <Confirm
          title={words.linkRemoveAsk}
          confirmLabel={words.linkRemove}
          danger
          onConfirm={async () => {
            await client.call("copy-remove", { params: { id: asking.id } });
            load();
            onChanged();
          }}
          onClose={() => setAsking(null)}
        >
          {removeAgentLinkAsk(asking, hosts)}
        </Confirm>
      )}
    </>
  );
}
