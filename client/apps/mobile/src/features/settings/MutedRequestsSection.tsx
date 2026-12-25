/** Settings → Muted requests: the machines and sessions whose access requests are refused, with Unmute. */
import { useCallback, useEffect, useState } from "react";
import { View } from "react-native";
import { muteName, newestOnly, settingsEvent } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import type { Machine, Mute, Session } from "@cadenza/app-transport/api";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { LinkButton } from "../../ui/LinkButton";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { useSourceChanges } from "../sources/useSourceChanges";
import { useLoadError } from "./settingsErrors";

export function MutedRequestsSection(props: { title: string }) {
  const { client } = useApp();
  const { toast } = useShell();
  const [mutes, setMutes] = useState<Mute[]>([]);
  const [machines, setMachines] = useState<Machine[]>([]);
  const [sessions, setSessions] = useState<Session[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loadError, setLoadError] = useState("");
  const ownError = useLoadError("mutes", loadError);

  const [ask] = useState(newestOnly);
  const load = useCallback(async () => {
    const newest = ask();
    try {
      const [mu, ma, se] = await Promise.all([client.call("mutes"), client.call("machines"), client.call("sessions")]);
      if (!newest()) return;
      setMutes(mu.mutes);
      setMachines(ma.machines);
      setSessions(se.sessions);
      setLoadError("");
    } catch (err) {
      if (newest()) setLoadError(errorText(err));
    }
  }, [client, ask]);

  useEffect(() => {
    void load();
  }, [load]);
  useSourceChanges(settingsEvent, () => void load());

  async function unmute(m: Mute) {
    const name = muteName(m, { titles: new Map(), machines, sessions });
    setBusy(true);
    setError("");
    try {
      await client.call("mute-remove", { params: { id: m.id } });
      toast(`${name} can ask again`);
      await load();
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  }

  if (mutes.length === 0) return error || ownError ? <Note tone="error">{error || ownError}</Note> : null;
  return (
    <View>
      <SectionLabel>{props.title}</SectionLabel>
      <CellGroup>
        {mutes.map((m) => {
          const name = muteName(m, { titles: new Map(), machines, sessions });
          return (
            <Cell
              key={m.id}
              title={name}
              sub={S.settings.mutedHint}
              right={
                <LinkButton
                  label={S.settings.unmute}
                  accessibilityLabel={`${S.settings.unmute} ${name}`}
                  disabled={busy}
                  onPress={() => void unmute(m)}
                  testID={`unmute-${m.id}`}
                />
              }
            />
          );
        })}
      </CellGroup>
      {error ? <Note tone="error">{error}</Note> : null}
    </View>
  );
}
