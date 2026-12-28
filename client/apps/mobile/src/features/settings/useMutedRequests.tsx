import { useCallback, useState } from "react";
import { muteName, settingsEvent } from "@cadenza/app-state";
import type { Mute } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { useApp } from "../../context";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SettingRow } from "../../ui/SettingRow";
import { SettingSheet } from "../../ui/SettingSheet";
import { useSourceChanges } from "../sources/useSourceChanges";
import { useSectionData } from "./useSectionData";

/** Agent access → Muted requests: the machines and sessions whose access requests are refused, each with Unmute. Null while nothing is muted:
 * a group draws no line for what isn't there. */
export function useMutedRequests() {
  const { client } = useApp();
  const [open, setOpen] = useState(false);
  const fetchAll = useCallback(async () => {
    const [mu, ma, se] = await Promise.all([client.call("mutes"), client.call("machines"), client.call("sessions")]);
    return { mutes: mu.mutes, machines: ma.machines, sessions: se.sessions };
  }, [client]);
  const { data, busy, error, act, reload } = useSectionData("mutes", fetchAll);
  useSourceChanges(settingsEvent, () => void reload());
  const mutes = data?.mutes ?? [];
  const nameOf = (m: Mute) => muteName(m, { titles: new Map(), machines: data?.machines ?? [], sessions: data?.sessions ?? [] });
  if (!mutes.length) return null;
  return (
    <>
      <SettingRow title={S.settings.mutedRequests} value={String(mutes.length)} chevron onPress={() => setOpen(true)} testID="muted" />
      <SettingSheet visible={open} title={S.settings.mutedRequests} onClose={() => setOpen(false)} testID="muted-sheet">
        <CellGroup>
          {mutes.map((m) => (
            <SettingRow
              key={m.id}
              title={nameOf(m)}
              right={
                <LinkButton
                  label={S.settings.unmute}
                  accessibilityLabel={`${S.settings.unmute} ${nameOf(m)}`}
                  disabled={busy}
                  onPress={() => void act(() => client.call("mute-remove", { params: { id: m.id } }), `${nameOf(m)} can ask again`)}
                  testID={`unmute-${m.id}`}
                />
              }
            />
          ))}
        </CellGroup>
        {error ? <Note tone="error">{error}</Note> : null}
      </SettingSheet>
    </>
  );
}
