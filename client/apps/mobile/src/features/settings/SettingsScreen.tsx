import { useRef, useState } from "react";
import { sourceHint, type Source } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { SourceScope, useShell } from "../../app/shell";
import type { Screen } from "../../lib/nav";
import { APPEARANCES } from "../../lib/palette";
import { runningVersion } from "../../native/appVersion";
import { CellGroup } from "../../ui/CellGroup";
import { Gap, SettingLabel, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { MovedNotice } from "../sources/MovedNotice";
import { LeaveRows } from "./LeaveRows";
import { NotificationsRow } from "./NotificationsRow";
import { troubleOf, useServerFacts } from "./serverFacts";
import { SourceRows } from "./SourceRows";
import { syncPausedFor } from "./syncPaused";
import { useNotes } from "./useNotes";

const W = S.phoneSettings;

/** Settings: this phone's pages and its sources. With one source, its rows stand here instead of a list. */
export function SettingsScreen({ at = 0 }: { at?: number }) {
  const { sources, nav, appearance, settingsSync } = useShell();
  const notes = useNotes();
  const list = sources.list ?? [];
  const [start] = useState({ x: 0, y: at });
  const y = useRef(at);
  /** Opens a row's screen; Back returns to that row. */
  const open = (screen: Screen) => {
    nav({ type: "replace", screen: { name: "settings", at: y.current } });
    nav({ type: "push", screen });
  };
  const [only] = list;
  const one = only && list.length === 1 && sources.conns[only.id]?.signedIn ? only : undefined;
  const paused = !!settingsSync && !!syncPausedFor(settingsSync.choice, sources);
  return (
    <SettingPage
      title={W.title}
      onBack={() => nav({ type: "pop" })}
      scroll={{
        contentOffset: start,
        scrollEventThrottle: 16,
        onScroll: (e) => {
          y.current = e.nativeEvent.contentOffset.y;
        },
      }}
      testID="settings"
    >
      <CellGroup>
        <NotificationsRow onPress={() => open({ name: "notifications" })} testID="row-notifications" />
        <SettingRow
          icon="sun"
          title={W.appearance}
          value={APPEARANCES.find((a) => a.value === appearance)?.label}
          chevron
          onPress={() => open({ name: "setting", page: "appearance" })}
          testID="row-appearance"
        />
        <SettingRow
          icon="pen"
          title={W.newNotes}
          value={!notes.ready ? undefined : notes.onPhone || notes.start === "owner" ? W.onlyYou : notes.answer(notes.saved)}
          chevron
          onPress={() => open({ name: "setting", page: "notes" })}
          testID="row-notes"
        />
      </CellGroup>
      {one ? (
        <>
          <SettingLabel>{one.name}</SettingLabel>
          <MovedNotice source={one} />
          <SourceScope sourceId={one.id}>
            <SourceRows onOpen={open} />
          </SourceScope>
        </>
      ) : list.length ? (
        <>
          <SettingLabel>{W.servers}</SettingLabel>
          <CellGroup>
            {list.map((s) => (
              <ServerRow key={s.id} source={s} onPress={() => open({ name: "source-settings", source: s.id })} />
            ))}
          </CellGroup>
        </>
      ) : null}
      <Gap />
      <CellGroup>
        <SettingRow
          icon="sync"
          title={W.sync}
          value={paused ? W.paused : settingsSync?.choice.on ? W.on : W.off}
          bad={paused}
          chevron
          onPress={() => open({ name: "setting", page: "sync" })}
          testID="row-sync"
        />
        <SettingRow
          icon="plus"
          tone="add"
          title={W.addServer}
          chevron
          onPress={() => open({ name: "add-source" })}
          testID="row-add-source"
        />
        <SettingRow
          icon="info"
          title={W.about}
          value={runningVersion() ?? undefined}
          chevron
          onPress={() => open({ name: "setting", page: "about" })}
          testID="row-about"
        />
      </CellGroup>
      {one ? (
        <>
          <Gap />
          <LeaveRows source={one} />
        </>
      ) : null}
    </SettingPage>
  );
}

/** One of several servers: what is wrong there, or what it is. */
function ServerRow({ source: s, onPress }: { source: Source; onPress: () => void }) {
  const { sources } = useShell();
  const conn = sources.conns[s.id];
  const fault = troubleOf(useServerFacts(conn?.signedIn ? conn.client : undefined));
  const trouble = sources.movedTo?.[s.id] ? S.sources.moved : fault;
  return (
    <SettingRow
      icon="server"
      title={s.name}
      hint={sourceHint(sources.list ?? [], s)}
      value={!conn?.signedIn ? W.signedOut : (trouble ?? sources.modes?.[s.id])}
      bad={!!trouble}
      chevron
      onPress={onPress}
      testID={`source-${s.id}`}
    />
  );
}
