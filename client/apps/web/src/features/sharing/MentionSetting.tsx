/** Only a server with mentions returns a level. A failed save keeps the last confirmed choice. */
import { useMentionLevel } from "./useMentionLevel.ts";
import { S } from "@cadenza/strings";
import { ErrorText, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

export function MentionSetting() {
  const { client } = useServices();
  const [level, setLevel, allowed, setAllowed] = useMentionLevel();
  const save = useAction(async (body: { level: string } | { forget: string }) => {
    await client.call("settings-mentions-set", { body });
    if ("level" in body) {
      setLevel(body.level);
      if (body.level === "off") setAllowed([]);
    } else setAllowed(allowed.filter((p) => p.id !== body.forget));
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
            When an agent mentions someone
            <small id="mention-rule">
              {level === "off" ? S.sharing.mentionOff : allowed.length ? S.sharing.mentionKnown : S.sharing.mentionFirst}
            </small>
          </span>
          <select
            id="agent-mentions"
            className="select set-inline"
            aria-describedby={level === "off" ? "mention-rule" : "mention-rule mention-level"}
            disabled={save.busy}
            value={level}
            onChange={(e) => void save.run({ level: e.target.value })}
          >
            <option value="off">Off</option>
            <option value="view">Can view</option>
            <option value="edit">Can edit</option>
          </select>
        </li>
      </ul>
      {level !== "off" && (
        <p className="set-note" id="mention-level">
          {level === "edit"
            ? "After accepting, they can edit, answer your agents and approve plans."
            : "When an agent writes @name, that person can read the artifact after accepting."}
        </p>
      )}
      {allowed.length > 0 && (
        <>
          <h3 className="set-lbl">{S.sharing.mentionAllowed}</h3>
          <ul className="set-cells">
            {allowed.map(({ id, handle }) => (
              <li key={id} className="set-cell">
                <span className="set-tx">@{handle}</span>
                <button
                  type="button"
                  className="set-link"
                  disabled={save.busy}
                  aria-label={`Ask again for @${handle}`}
                  onClick={() => void save.run({ forget: id })}
                >
                  {S.sharing.mentionForget}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
      <ErrorText error={save.error} />
    </>
  );
}
