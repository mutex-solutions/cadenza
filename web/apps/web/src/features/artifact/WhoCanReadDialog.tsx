import { LEVEL_NAMES, type ArtifactAccess, type Names, type Rule } from "@cadenza/core";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import { GrantList } from "./GrantList.tsx";
import { Dialog } from "./ui/Dialog.tsx";

const RULES: { rule: Rule; label: (level: number) => string; sub: string }[] = [
  { rule: "follow", label: (l) => `Follow the level: ${LEVEL_NAMES[l] ?? "Same machine"}`, sub: "Default. Changes when you change Settings → Access" },
  { rule: "owner", label: () => "Only you", sub: "No agent reads it unless you allow it below" },
  { rule: "machine", label: () => "Agents on one machine", sub: "Every session on the machine you pick" },
  { rule: "agents", label: () => "All my agents", sub: "Any session on any machine" },
];

/**
 * Who can read this (R15–R17, R24a): the rule for this artifact, the
 * permissions given beyond it, and Hidden. Every change saves at once.
 */
export function WhoCanReadDialog({
  access,
  level,
  names,
  onClose,
  onChanged,
}: {
  access: ArtifactAccess;
  level: number;
  names: Names;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { client } = useServices();
  const set = useAction(async (next: Partial<Pick<ArtifactAccess, "rule" | "machine_id" | "hidden">>) => {
    const merged = { rule: access.rule, machine_id: access.machine_id, hidden: access.hidden, ...next };
    if (merged.rule !== "machine") merged.machine_id = undefined;
    await client.call("artifact-access-set", { params: { id: access.artifact_id }, body: merged });
    onChanged();
  });
  const firstMachine = names.machines[0]?.id;

  return (
    <Dialog title="Who can read this" onClose={onClose}>
      <p className="cz-hint">
        Agents see what exists. Without asking they read: <b>{LEVEL_NAMES[level] ?? "Same machine"}</b> (Settings → Access). Anything else needs
        your OK.
      </p>
      <div className="cz-radios" role="radiogroup" aria-label="Who can read this">
        {RULES.map((r) => (
          <button
            key={r.rule}
            type="button"
            role="radio"
            aria-checked={access.rule === r.rule}
            disabled={set.busy || (r.rule === "machine" && !firstMachine)}
            onClick={() => void set.run({ rule: r.rule, machine_id: r.rule === "machine" ? (access.machine_id ?? firstMachine) : undefined })}
          >
            <span className="cz-rl">
              {r.label(level)}
              <small>{r.sub}</small>
            </span>
            {access.rule === r.rule && <span aria-hidden="true">✓</span>}
          </button>
        ))}
      </div>
      {access.rule === "machine" && (
        <label className="cz-inline-field">
          Machine
          <select value={access.machine_id ?? ""} onChange={(e) => void set.run({ machine_id: e.target.value })} disabled={set.busy}>
            {names.machines.map((m) => (
              <option key={m.id} value={m.id}>
                {m.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <GrantList access={access} names={names} onChanged={onChanged} />
      <div className="cz-switch-row">
        <span>
          Hidden from agents' list
          <small>{access.hidden ? "Agents don't see it exists, and can't ask for it." : "Agents see its name and can ask to open it."}</small>
        </span>
        <button
          type="button"
          role="switch"
          aria-checked={access.hidden}
          aria-label="Hidden from agents' list"
          className="cz-switch"
          disabled={set.busy}
          onClick={() => void set.run({ hidden: !access.hidden })}
        />
      </div>
      <ErrorText error={set.error} />
      <p className="cz-hint">
        Access covers future versions too. Removing it stops new reads right away; copies an agent already downloaded stay on its machine.
      </p>
    </Dialog>
  );
}
