import { useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { PlainError } from "@cadenza/app-transport";
import { whenShort, type JoinMode, type SyncCategory } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { MONO, useTheme } from "../../theme";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { PickSheet } from "../../ui/PickSheet";
import { SettingSwitch } from "../../ui/SettingChoice";
import { Gap, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { Sheet } from "../../ui/Sheet";
import { Text } from "../../ui/Text";
import { syncPausedFor } from "./syncPaused";

const W = S.phoneSettings;

const WHAT: { category: SyncCategory; title: string }[] = [
  { category: "appearance", title: W.appearance },
  { category: "notifications", title: W.notifications },
  { category: "notes", title: W.notePrivacy },
  { category: "sources", title: W.serverList },
];

/**
 * Settings → Settings sync, like VS Code's: off until turned on, then the chosen settings follow the source picked to sync
 * through. With more than one source signed in, turning it on first asks which one; the first time, when that source
 * already holds other settings, it asks whose to keep. It only ever talks to the source picked: when that one is signed
 * out, sync pauses and nothing is sent or deleted elsewhere.
 */
export function SyncPage() {
  const { settingsSync: sync, sources, nav } = useShell();
  const { colors } = useTheme();
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [asking, setAsking] = useState(false);
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);
  const resumed = useRef(false);
  const waiting = !!sync && sync.choice.on && !sync.choice.joined && !busy && !asking;
  const waitingOn = waiting && !syncPausedFor(sync.choice, sources);
  // Sync chosen while adding a source, when that source already holds settings: ask here whose to keep.
  useEffect(() => {
    if (!waitingOn || resumed.current || !sync) return;
    resumed.current = true;
    void sync.turnOn(sync.choice.through, sync.choice.categories).then(
      (ask) => ask && setAsking(true),
      () => undefined,
    );
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when the source picked is signed in
  }, [waitingOn]);
  if (!sync) return null;
  const { choice } = sync;
  const signedIn = Object.values(sources.conns).filter((c) => c.signedIn);
  // Never another source in place of the one picked: a signed-out pick pauses sync.
  const paused = syncPausedFor(choice, sources) !== undefined;
  const picked = (sources.list ?? []).find((s) => s.url === choice.through);
  const name = picked?.name ?? choice.through;
  const run = async (f: () => Promise<void>) => {
    setError("");
    setBusy(true);
    try {
      await f();
    } catch (e) {
      setError(errorText(e));
    } finally {
      setBusy(false);
    }
  };
  const start = (url: string, categories = choice.categories) =>
    run(async () => {
      resumed.current = true;
      if (await sync.turnOn(url, categories)) setAsking(true);
    });
  const turn = (on: boolean) => {
    if (!on) return sync.setChoice({ ...choice, on: false });
    if (signedIn.length > 1) return setPicking(true);
    if (signedIn[0]) void start(signedIn[0].source.url);
  };
  const pick = (url: string) => {
    // It closes at once: whose settings to keep may be asked next.
    setPicking(false);
    if (!choice.on || url !== choice.through) void start(url);
  };
  const toggle = (c: SyncCategory) => {
    if (choice.categories.includes(c)) sync.setChoice({ ...choice, categories: choice.categories.filter((x) => x !== c) });
    else void start(choice.through, [...choice.categories, c]);
  };
  const answer = (mode: JoinMode) =>
    run(async () => {
      await sync.join(mode);
      setAsking(false);
    });
  const deleteCopy = () =>
    run(async () => {
      // Checked again now: the source picked, or nothing.
      const target = Object.values(sources.conns).find((c) => c.signedIn && c.source.url === choice.through);
      if (!target) throw new PlainError(`Sign in to ${name} again to delete its synced settings.`);
      await target.client.call("synced-settings-clear");
      sync.setChoice({ ...choice, on: false, joined: false });
      setDeleting(false);
    });
  const choices = signedIn.length > 1 || (paused && signedIn.length > 0);
  return (
    <SettingPage title={W.sync} onBack={() => nav({ type: "pop" })} testID="sync-page">
      <CellGroup>
        <SettingSwitch
          title={W.syncPhone}
          value={choice.on}
          onChange={turn}
          disabled={busy || (!choice.on && !signedIn.length)}
          testID="settings-sync"
        />
      </CellGroup>
      {choice.on ? (
        <>
          <Gap />
          <CellGroup>
            {WHAT.map((w) => (
              <SettingSwitch
                key={w.category}
                title={w.title}
                value={choice.categories.includes(w.category)}
                onChange={() => toggle(w.category)}
                disabled={busy}
                testID={`sync-${w.category}`}
              />
            ))}
          </CellGroup>
          <Gap />
          <CellGroup>
            <SettingRow
              title={W.server}
              value={name}
              chevron={choices}
              onPress={choices ? () => setPicking(true) : undefined}
              testID="sync-through"
            />
            {paused ? (
              <FaultRow
                words={W.paused}
                who={name}
                fix={{
                  label: W.signIn,
                  onPress: () => nav({ type: "push", screen: { name: "add-source", url: choice.through, trusted: true } }),
                }}
                testID="sync-paused"
              />
            ) : (
              <SettingRow title={W.lastSynced} value={choice.joined && sync.last ? whenShort(sync.last) : undefined} testID="sync-last" />
            )}
            <SettingRow
              title={W.deleteCopy}
              tone="danger"
              disabled={paused || busy}
              onPress={() => setDeleting(true)}
              testID="sync-delete"
            />
          </CellGroup>
        </>
      ) : null}
      {error && !deleting ? <Note tone="error">{error}</Note> : null}
      <PickSheet
        visible={picking}
        title={W.server}
        options={signedIn.map((c) => ({ value: c.source.url, label: c.source.name }))}
        value={choice.on ? choice.through : undefined}
        onPick={pick}
        onClose={() => setPicking(false)}
        testID="sync-choose"
      />
      <Sheet
        visible={asking}
        title="Which settings should this phone use?"
        onClose={() => {
          setAsking(false);
          sync.setChoice({ ...choice, on: false, joined: false });
        }}
        testID="sync-join"
      >
        <Text style={[styles.message, { color: colors.text2 }]}>
          {name} already has settings from your other devices. Server lists are always combined: nothing is removed from either list.
        </Text>
        <View style={styles.actions}>
          <Button title="Use synced settings" kind="primary" busy={busy} onPress={() => void answer("theirs")} testID="sync-join-theirs" />
          <Button title="Use this device's settings" disabled={busy} onPress={() => void answer("mine")} testID="sync-join-mine" />
        </View>
      </Sheet>
      <ConfirmSheet
        visible={deleting}
        title={`Stop syncing and delete synced settings on ${name}?`}
        message={`This phone stops syncing and the synced copy on ${name} (${choice.through}) is deleted. Other phones and browsers keep their settings and save them again the next time they sync.`}
        confirmLabel="Stop and delete"
        cancelLabel="Keep syncing"
        danger
        busy={busy}
        error={error}
        onConfirm={() => void deleteCopy()}
        onCancel={() => setDeleting(false)}
      />
    </SettingPage>
  );
}

const styles = StyleSheet.create({
  message: { fontFamily: MONO, fontSize: 15, lineHeight: 21, marginBottom: 16 },
  actions: { gap: 10 },
});
