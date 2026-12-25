/** The copies a source holds, each with Unpublish or Take back: the way to take one down once its original is deleted and has no Share left. */
import { useState } from "react";
import { copyWhere, removeCopyAsk } from "@cadenza/app-state";
import type { SentCopy } from "@cadenza/app-transport/api";
import { Confirm } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const undo = (c: SentCopy) => (c.audience === "public" ? "Unpublish" : "Take back");

export function HostCopies({
  copies,
  name,
  disconnected,
  onChanged,
}: {
  copies: SentCopy[];
  /** The source. */ name: string;
  disconnected?: boolean;
  onChanged: () => void;
}) {
  const { client } = useServices();
  const [asking, setAsking] = useState<SentCopy | null>(null);
  if (copies.length === 0) return null;
  return (
    <details className="set-copies">
      <summary className="set-link">Copies on {name}</summary>
      <ul>
        {copies.map((c) => (
          <li key={c.id} className="set-cell">
            <span className="set-tx">
              <span className="set-ink">{c.title}</span>
              {c.audience === "public" && c.link ? (
                <small className="mono">
                  <a href={c.link} target="_blank" rel="noopener noreferrer">
                    {c.link}
                  </a>
                </small>
              ) : (
                <small>{copyWhere(c)}</small>
              )}
            </span>
            <button type="button" className="set-link bad" aria-label={`${undo(c)}: ${c.title}`} onClick={() => setAsking(c)}>
              {undo(c)}
            </button>
          </li>
        ))}
      </ul>
      {asking && (
        <Confirm
          title={asking.audience === "public" ? "Unpublish this page?" : "Take this copy back?"}
          confirmLabel={undo(asking)}
          danger
          onConfirm={async () => {
            await client.call("copy-remove", { params: { id: asking.id } });
            onChanged();
          }}
          onClose={() => setAsking(null)}
        >
          {removeCopyAsk(asking, name, disconnected)}
        </Confirm>
      )}
    </details>
  );
}
