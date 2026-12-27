/** People → what an agent may give by writing a name. No row on an older source. */
import { S } from "@cadenza/strings";
import { MentionsFailed } from "../sharing/MentionsFailed";
import { useMentionLevel } from "../sharing/useMentionLevel";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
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
  const { level, setLevel, allowed, forget, failed, retry } = useMentionLevel(client, sync);
  const act = useAct(() => {});
  if (failed) return <MentionsFailed onRetry={retry} />;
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
      {level !== "off" && <Note>{allowed.length ? S.sharing.mentionKnown : S.sharing.mentionFirst}</Note>}
      {allowed.length > 0 && (
        <>
          <SectionLabel>{S.sharing.mentionAllowed}</SectionLabel>
          <CellGroup>
            {allowed.map(({ id, handle, name }) => (
              <Cell
                key={id}
                title={name || `@${handle}`}
                sub={name ? `@${handle}` : undefined}
                right={
                  <LinkButton
                    label={S.sharing.mentionForget}
                    accessibilityLabel={`Ask again for @${handle}`}
                    disabled={act.busy}
                    onPress={() =>
                      void act.run(async () => {
                        await client.call("settings-mentions-set", { body: { forget: id } });
                        forget(id);
                      })
                    }
                  />
                }
              />
            ))}
          </CellGroup>
        </>
      )}
      {act.error ? <Note tone="error">{act.error}</Note> : null}
    </>
  );
}
