/** Only a server with mentions returns a level. A failed save keeps the last confirmed choice. */
import { useMentionLevel } from "./useMentionLevel.ts";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function MentionSetting() {
  const { client } = useServices();
  const [level, setLevel] = useMentionLevel();
  const save = useAction(async (next: string) => {
    await client.call("settings-mentions-set", { body: { level: next } });
    setLevel(next);
  });
  if (!level) return null;
  return (
    <>
      <h2 className="set-lbl">
        <label htmlFor="agent-mentions">Mentions by agents</label>
      </h2>
      <ul className="set-cells">
        <li className="set-cell set-request">
          <span className="set-tx">
            Agents may share with people you know
            <small id="mention-rule">People you know have accepted something from you before. You’re asked once for each new person.</small>
          </span>
          <select
            id="agent-mentions"
            className="select set-inline"
            aria-describedby="mention-rule mention-level"
            disabled={save.busy}
            value={level}
            onChange={(e) => void save.run(e.target.value)}
          >
            <option value="off">Off</option>
            <option value="view">Can view</option>
            <option value="edit">Can edit</option>
          </select>
        </li>
      </ul>
      <p className="set-note" id="mention-level">
        {level === "off"
          ? "Every mention asks you first."
          : level === "edit"
            ? "After accepting, they can edit, answer your agents and approve plans."
            : "When an agent writes @name, that person can read the artifact after accepting."}
      </p>
      <ErrorText error={save.error} />
    </>
  );
}
