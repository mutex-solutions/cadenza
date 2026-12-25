import { useState } from "react";
import {
  canSwitchEditing,
  editWords,
  grantLabel,
  grantRole,
  makerRow,
  sessionName,
  settingEditors,
  stillEditsLine,
  stillReadsLine,
  type Names,
} from "@cadenza/app-state";
import type { ArtifactAccess, Grant } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { EditGives, useFollowing } from "../../app/EditGives.tsx";
import { useServices } from "../../app/services.tsx";

/**
 * "Also allowed": the agent that made it, then permissions given beyond the rule, each with Remove and, for a session,
 * Can edit or Can view; and Give access.
 */
export function GrantList({
  access,
  level,
  names,
  artifact,
  onChanged,
}: {
  access: ArtifactAccess;
  level: number;
  names: Names;
  artifact: { kind?: string; origin?: unknown };
  onChanged: () => void;
}) {
  const { client } = useServices();
  const [adding, setAdding] = useState(false);
  const [pick, setPick] = useState("");

  /** The session last removed: it may edit or read this another way. */
  const [removed, setRemoved] = useState<string>();
  const maker = makerRow(access);
  const bySetting = settingEditors(access);
  // Worked out each time: another rule can open or close it while this is on screen.
  const still = removed && (stillEditsLine(removed, access) ?? stillReadsLine(removed, access, level, names));
  const switches = access.grants.some((g) => canSwitchEditing(g, artifact));
  const following = useFollowing(switches ? access.artifact_id : undefined);

  const remove = useAction(async (g: Grant) => {
    await client.call("grant-remove", { params: { id: g.id } });
    setRemoved(g.scope === "session" ? g.subject_id : undefined);
    onChanged();
  });
  const allowEdit = useAction(async (g: Grant, can_edit: boolean) => {
    await client.call("grant-edit", { params: { id: g.id }, body: { can_edit } });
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
        {maker && (
          <li>
            <span>{maker.who}</span>
            <span className="cz-muted">{maker.what}</span>
          </li>
        )}
        {access.grants.length === 0 && !maker && bySetting.length === 0 && <li className="cz-muted">Nobody yet</li>}
        {access.grants.map((g) => (
          <li key={g.id}>
            <span>{grantLabel(g, names)}</span>
            {canSwitchEditing(g, artifact) && (
              <select
                className="select"
                aria-label={`${grantLabel(g, names)}: can edit or view`}
                value={grantRole(g)}
                disabled={allowEdit.busy}
                onChange={(e) => {
                  const edit = e.target.value === editWords.canEdit;
                  if (!edit || following.ready) void allowEdit.run(g, edit);
                }}
              >
                <option disabled={!g.can_edit && !following.ready}>{editWords.canEdit}</option>
                <option>{editWords.canView}</option>
              </select>
            )}
            <button type="button" className="cz-link" onClick={() => void remove.run(g)} disabled={remove.busy}>
              Remove
            </button>
          </li>
        ))}
        <li>
          {adding ? (
            <span className="cz-inline-field">
              <select className="select" aria-label="Give access to" value={pick} onChange={(e) => setPick(e.target.value)}>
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
        {/* Last: there can be many, and none of them is changed here. */}
        {bySetting.map((e) => (
          <li key={e.session_id}>
            <span>{e.who}</span>
            <span className="cz-muted">{e.what}</span>
          </li>
        ))}
      </ul>
      {switches && (
        <p className="cz-hint cz-gives">
          {editWords.canEdit}: <EditGives following={following} />
        </p>
      )}
      {still && (
        <p className="cz-hint" role="status">
          {still}
        </p>
      )}
      <ErrorText error={remove.error ?? allowEdit.error ?? add.error} />
    </div>
  );
}
