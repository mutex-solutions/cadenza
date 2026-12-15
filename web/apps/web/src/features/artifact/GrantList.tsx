import { useState } from "react";
import { grantLabel, sessionName, type Names } from "@cadenza/app-state";
import type { ArtifactAccess } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

/**
 * "Also allowed": permissions given beyond the rule, each with Remove, and
 * Give access to a machine's agents or one session (R16, grant-add).
 */
export function GrantList({ access, names, onChanged }: { access: ArtifactAccess; names: Names; onChanged: () => void }) {
  const { client } = useServices();
  const [adding, setAdding] = useState(false);
  const [pick, setPick] = useState("");

  const remove = useAction(async (id: string) => {
    await client.call("grant-remove", { params: { id } });
    onChanged();
  });
  const add = useAction(async (value: string) => {
    const [scope, subject_id] = value.split(":") as [string, string];
    await client.call("grant-add", { body: { artifact_id: access.artifact_id, scope, subject_id } });
    setAdding(false);
    setPick("");
    onChanged();
  });

  return (
    <div className="cz-grants">
      <div className="cz-lbl">Also allowed</div>
      <ul className="cz-cells">
        {access.grants.length === 0 && <li className="cz-muted">Nobody yet</li>}
        {access.grants.map((g) => (
          <li key={g.id}>
            <span>{grantLabel(g, names)}</span>
            <button type="button" className="cz-link" onClick={() => void remove.run(g.id)} disabled={remove.busy}>
              Remove
            </button>
          </li>
        ))}
        <li>
          {adding ? (
            <span className="cz-inline-field">
              <select aria-label="Give access to" value={pick} onChange={(e) => setPick(e.target.value)}>
                <option value="">Choose…</option>
                {names.machines.map((m) => (
                  <option key={m.id} value={`machine:${m.id}`}>
                    Agents on {m.name}
                  </option>
                ))}
                {names.sessions.map((s) => (
                  <option key={s.id} value={`session:${s.id}`}>
                    {sessionName(names, s.id)} on {s.machine}
                  </option>
                ))}
              </select>
              <button type="button" className="cz-btn primary" disabled={!pick || add.busy} onClick={() => void add.run(pick)}>
                Give access
              </button>
            </span>
          ) : (
            <button type="button" className="cz-link" onClick={() => setAdding(true)}>
              + Give access
            </button>
          )}
        </li>
      </ul>
      <ErrorText error={remove.error ?? add.error} />
    </div>
  );
}
