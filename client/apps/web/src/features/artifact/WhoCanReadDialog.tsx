import { accessLine, LEVEL_NAMES, type Names, type Rule } from "@cadenza/app-state";
import type { ArtifactAccess } from "@cadenza/app-transport/api";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { AlsoLinks } from "../sharing/AlsoLinks.tsx";
import { useSourceHere } from "../sources/useSourceHere.ts";
import { GrantList } from "./GrantList.tsx";
import { Dialog } from "./ui/Dialog.tsx";
import { Radio } from "./ui/Radio.tsx";

const RULES: { rule: Rule; icon?: "me" | "agents"; label: (level: number) => string; sub: string }[] = [
  // No sign: what it means changes with the level.
  {
    rule: "follow",
    label: (l) => `Follow my access level: ${LEVEL_NAMES[l] ?? "Same computer"}`,
    sub: "Default. Follows Settings → Agent access",
  },
  { rule: "owner", icon: "me", label: () => "Only you", sub: "No agent reads it unless you allow it below" },
  { rule: "machine", icon: "agents", label: () => "Agents on one CLI", sub: "Every session on the CLI you pick" },
  { rule: "agents", icon: "agents", label: () => "All my agents", sub: "Any session on any CLI" },
];

/** Agent access: the rule, the permissions given beyond it, and Hidden. Every change saves at once. */
export function WhoCanReadDialog({
  access,
  level,
  names,
  artifact,
  onClose,
  onChanged,
}: {
  /** What it is: uploads and copies from others can't be edited. */
  artifact: { kind?: string; origin?: unknown };
  access: ArtifactAccess;
  level: number;
  names: Names;
  onClose: () => void;
  onChanged: () => void;
}) {
  const { client } = useServices();
  const source = useSourceHere();
  const set = useAction(async (next: Partial<Pick<ArtifactAccess, "rule" | "machine_id" | "hidden">>) => {
    const merged = { rule: access.rule, machine_id: access.machine_id, hidden: access.hidden, ...next };
    if (merged.rule !== "machine") merged.machine_id = undefined;
    await client.call("artifact-access-set", { params: { id: access.artifact_id }, body: merged });
    onChanged();
  });
  const line = artifact.kind === "canvas" ? accessLine(access) : "";
  // Hiding is for agents that can't read it, and none is left: it holds again once another rule is chosen.
  const all = access.rule === "agents";
  const firstMachine = names.machines[0]?.id;

  return (
    <Dialog title="Agent access" onClose={onClose}>
      {source && (
        <p className="cz-hint">
          <b>Agents on {source.name}</b>
        </p>
      )}
      <p className="cz-hint">
        {access.hidden ? "Without asking agents read:" : "Agents see what exists. Without asking they read:"}{" "}
        <b>{LEVEL_NAMES[level] ?? "Same computer"}</b> (Settings → Agent access). Anything else needs your OK.
      </p>
      <AlsoLinks about="artifact" className="cz-hint" />
      <div className="cz-radios" role="radiogroup" aria-label="Agent access">
        {RULES.map((r) => (
          <Radio
            key={r.rule}
            checked={access.rule === r.rule}
            icon={r.icon}
            label={r.label(level)}
            sub={access.rule === r.rule && line && line !== r.label(level) ? line : r.sub}
            disabled={set.busy || (r.rule === "machine" && !firstMachine)}
            onPick={() =>
              void set.run({ rule: r.rule, machine_id: r.rule === "machine" ? (access.machine_id ?? firstMachine) : undefined })
            }
          />
        ))}
      </div>
      {access.rule === "machine" && (
        <label className="cz-inline-field">
          Machine
          <select
            className="select"
            value={access.machine_id ?? ""}
            onChange={(e) => void set.run({ machine_id: e.target.value })}
            disabled={set.busy}
          >
            {names.machines.map((m) => (
              <option key={m.id} value={m.id}>
                {m.name}
              </option>
            ))}
          </select>
        </label>
      )}
      <GrantList access={access} level={level} names={names} artifact={artifact} onChanged={onChanged} />
      <div className="cz-switch-row">
        <span>
          Hide from agents
          <small>
            {all
              ? "All my agents can read it."
              : access.hidden
                ? "Agents that can't read it don't know it exists."
                : "Agents see its title and ask to open it."}
          </small>
        </span>
        <button
          type="button"
          role="switch"
          aria-checked={access.hidden && !all}
          aria-label="Hide from agents"
          className="cz-switch"
          disabled={set.busy || all}
          onClick={() => void set.run({ hidden: !access.hidden })}
        />
      </div>
      <ErrorText error={set.error} />
      <p className="cz-hint">
        Access covers future versions too. Removing it stops new reads right away; copies an agent already downloaded stay on its computer.
      </p>
    </Dialog>
  );
}
