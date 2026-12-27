/** People → what an agent may give by writing a name. No row on an older source. */
import { S } from "@cadenza/strings";
import { useMentionLevel } from "../sharing/useMentionLevel";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { useAct } from "../sharing/useAct";

const levels = [
  ["off", "Off", S.sharing.mentionOff],
  ["view", "Can view", "They can read the whole artifact after accepting."],
  ["edit", "Can edit", "They can also write, answer your agents and approve plans."],
] as const;

export function MentionSettings() {
  const { client, sync } = useApp();
  const { level, setLevel } = useMentionLevel(client, sync);
  const act = useAct(() => {});
  if (!levels.some(([v]) => v === level)) return null;
  return (
    <>
      <SectionLabel>Mentions by agents</SectionLabel>
      <CellGroup>
        {levels.map(([value, title, sub]) => (
          <Cell
            key={value}
            title={title}
            sub={sub}
            role="radio"
            checked={value === level}
            disabled={act.busy}
            onPress={() =>
              value !== level &&
              void act.run(async () => {
                await client.call("settings-mentions-set", { body: { level: value } });
                setLevel(value);
              })
            }
          />
        ))}
      </CellGroup>
      {level !== "off" && (
        <Note>
          When your agents write @name, this applies only to people who accepted something from you before. You’ll be asked once for each
          new person.
        </Note>
      )}
      {act.error ? <Note tone="error">{act.error}</Note> : null}
    </>
  );
}
