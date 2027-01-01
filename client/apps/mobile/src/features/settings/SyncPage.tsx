import { useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { PlainError } from "@cadenza/app-transport";
import { sourceHint, sourceWords, sourceId, whenShort, type JoinMode, type SyncCategory, type SyncChoice } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { CellGroup } from "../../ui/CellGroup";
import { FaultRow } from "../../ui/FaultRow";
import { Note } from "../../ui/Note";
import { PickSheet } from "../../ui/PickSheet";
import { SettingSwitch } from "../../ui/SettingChoice";
import { Gap, SettingPage } from "../../ui/SettingPage";
import { SettingRow } from "../../ui/SettingRow";
import { AskSheet, SettingSheet } from "../../ui/SettingSheet";
import { syncPausedFor } from "./syncPaused";
import { useSignedInThere } from "./useSignedInThere";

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
  const [error, setError] = useState("");
  const [deleting, setDeleting] = useState(false);
  const [asking, setAsking] = useState(!!sync?.proposal);
  /** Whether the source asked about holds no settings yet; it stays as it is while the question slides away. */
  const [empty, setEmpty] = useState(!!sync?.proposal?.empty);
  const cancel = sync?.cancel;
  useEffect(() => cancel, [cancel]);
  const [picking, setPicking] = useState(false);
  const [busy, setBusy] = useState(false);
  const resumed = useRef(false);
  /** What sync was before choosing another source or category: closing the question goes back to that. */
  const before = useRef<SyncChoice>(sync?.proposal && sync.choice.joined ? sync.choice : undefined);
  const waiting = !!sync && sync.choice.on && !sync.choice.joined && !busy && !asking;
  const waitingOn = waiting && !syncPausedFor(sync.choice, sources);
  // Sync chosen while adding a source, when that source already holds settings: ask here whose to keep.
  useEffect(() => {
    if (!waitingOn || resumed.current || !sync) return;
    void start(sync.choice.through);
    // eslint-disable-next-line react-hooks/exhaustive-deps -- once, when the source picked is signed in
  }, [waitingOn]);
  const choice = sync?.proposal ?? sync?.choice;
  const signedIn = Object.values(sources.conns).filter((c) => c.signedIn);
  // While sync is off the only source is the one it would use; one of several is still to be chosen.
  const there = choice?.on ? signedIn.find((c) => c.source.url === choice.through) : signedIn.length === 1 ? signedIn[0] : undefined;
  const who = useSignedInThere(there?.client, !!choice?.on);
  if (!sync || !choice) return null;
  // Never another source in place of the one picked: a signed-out pick pauses sync.
  const paused = syncPausedFor(choice, sources) !== undefined;
  const picked = (sources.list ?? []).find((s) => s.url === choice.through);
  const name = picked ? sourceWords(sources.list, picked) : sourceId(choice.through);
  const { stoppedAt } = sync;
  const stopped = (sources.list ?? []).find((s) => s.id === stoppedAt);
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
  const start = (url: string, categories = choice.categories, was?: SyncChoice) =>
    run(async () => {
      resumed.current = true;
      before.current = was;
      try {
        const ask = await sync.turnOn(url, categories);
        if (!ask) return;
        setEmpty(ask === "empty");
        setAsking(true);
      } catch (e) {
        if (was) sync.setChoice(was);
        throw e;
      }
    });
  const turn = (on: boolean) => {
    if (!on) return sync.setChoice({ ...choice, on: false });
    if (signedIn.length > 1) return setPicking(true);
    if (signedIn[0]) void start(signedIn[0].source.url);
  };
  const pick = (url: string) => {
    // It closes at once: whose settings to keep may be asked next.
    setPicking(false);
    if (!choice.on || url !== choice.through) void start(url, choice.categories, choice.joined ? choice : undefined);
  };
  const toggle = (c: SyncCategory) => {
    if (choice.categories.includes(c)) sync.setChoice({ ...choice, categories: choice.categories.filter((x) => x !== c) });
    else void start(choice.through, [...choice.categories, c], choice.joined ? choice : undefined);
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
      {/* Its room is kept, so that the switch stays where it is when the name comes. */}
      {there ? (
        <View
          testID="sync-who"
          style={styles.who}
          accessibilityElementsHidden={!who}
          importantForAccessibility={who ? "auto" : "no-hide-descendants"}
        >
          <Note>{who ? W.signedInAt(sourceWords(sources.list, there.source), who) : "\u00a0"}</Note>
        </View>
      ) : null}
      <CellGroup>
        <SettingSwitch
          title={W.syncPhone}
          value={choice.on}
          onChange={turn}
          disabled={busy || (!choice.on && !signedIn.length)}
          testID="settings-sync"
        />
      </CellGroup>
      {!choice.on && stoppedAt ? <Note>{W.offSince(stopped ? sourceWords(sources.list, stopped) : stoppedAt)}</Note> : null}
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
              value={picked?.name ?? name}
              valueHint={picked && sourceHint(sources.list ?? [], picked)}
              chevron={choices}
              disabled={busy}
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
      {error && !deleting && !asking ? <Note tone="error">{error}</Note> : null}
      <PickSheet
        visible={picking}
        title={W.server}
        options={signedIn.map((c) => ({ value: c.source.url, label: c.source.name, sub: sourceHint(sources.list ?? [], c.source) }))}
        value={choice.on ? choice.through : undefined}
        onPick={pick}
        onClose={() => setPicking(false)}
        testID="sync-choose"
      />
      <SettingSheet
        visible={asking && who !== undefined}
        title={W.whoseSettings}
        close={W.cancel}
        onClose={() => {
          setAsking(false);
          cancel?.();
          sync.setChoice(before.current ?? { ...choice, on: false, joined: false });
        }}
        testID="sync-join"
        act={
          <>
            {empty ? null : (
              <Button title={W.useSynced} kind="primary" busy={busy} onPress={() => void answer("theirs")} testID="sync-join-theirs" />
            )}
            <Button title={W.usePhones} disabled={busy} onPress={() => void answer("mine")} testID="sync-join-mine" />
          </>
        }
      >
        {error ? <Note tone="error">{error}</Note> : null}
        <Note>{W.whoseLine(name, who ?? "", empty, choice.categories.includes("sources"))}</Note>
      </SettingSheet>
      <AskSheet
        visible={deleting}
        title={W.deleteCopyAsk}
        line={W.deleteCopyLine(picked ? `${picked.name} (${sourceId(picked.url)})` : name)}
        yes={W.stopAndDelete}
        no={W.keepSyncing}
        busy={busy}
        error={error}
        onYes={() => void deleteCopy()}
        onNo={() => setDeleting(false)}
      />
    </SettingPage>
  );
}

/** As much room under the name as a note has above it. */
const styles = StyleSheet.create({ who: { paddingBottom: 8 } });
