import { useEffect, useState } from "react";
import { S } from "@cadenza/strings";
import { SourceScope, useShell } from "../../app/shell";
import { CellGroup } from "../../ui/CellGroup";
import { NameRow } from "../../ui/NameRow";
import { Gap, SettingPage } from "../../ui/SettingPage";
import { breaksAtDots, SettingRow } from "../../ui/SettingRow";
import { MovedNotice } from "../sources/MovedNotice";
import { LeaveRows } from "./LeaveRows";
import { SourceRows } from "./SourceRows";

/** One source: what this phone calls it, its settings while signed in, and the ways to leave it. */
export function SourceScreen({ sourceId }: { sourceId: string }) {
  const { sources, nav } = useShell();
  const source = sources.list?.find((s) => s.id === sourceId);
  const [typed, setTyped] = useState<string>();
  useEffect(() => setTyped(undefined), [source?.name]);
  if (!source) return null;
  return (
    <SettingPage title={typed?.trim() || source.name} about={sourceId} onBack={() => nav({ type: "pop" })} testID="source-settings">
      <CellGroup>
        <NameRow name={source.name} onType={setTyped} onSave={(name) => void sources.rename(sourceId, name)} testID="server-name" />
        <SettingRow title={S.phoneSettings.address} value={breaksAtDots(new URL(source.url).host)} testID="server-address" />
      </CellGroup>
      <MovedNotice source={source} />
      <Gap />
      {sources.conns[sourceId]?.signedIn ? (
        <SourceScope sourceId={sourceId}>
          <SourceRows onOpen={(screen) => nav({ type: "push", screen })} />
          <Gap />
        </SourceScope>
      ) : null}
      <LeaveRows source={source} />
    </SettingPage>
  );
}
