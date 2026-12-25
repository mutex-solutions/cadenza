import { useEffect, useRef, useState } from "react";
import { StyleSheet, View } from "react-native";
import { timeAgo, type JoinMode, type SyncCategory } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { Switch } from "../../ui/Switch";
import { Text } from "../../ui/Text";
import { useTheme } from "../../theme";

const WHAT: { category: SyncCategory; title: string; sub: string }[] = [
  { category: "appearance", title: "Appearance", sub: "Theme, style, colours, font and text size." },
  { category: "notifications", title: "Notifications", sub: "Which kinds notify you, private titles and quiet hours." },
  { category: "notes", title: "Notes", sub: "Who a new note starts for. Syncs through servers from 0.3.5." },
  { category: "sources", title: "List of sources", sub: "Addresses and names. Each phone signs in to each source itself." },
];

/**
 * Settings sync, like VS Code's: off until turned on, then the chosen settings follow the source picked to sync
 * through. With more than one source signed in, turning it on first asks which one and what syncs; the first time,
 * when that source already holds other settings, it asks whose to keep. It only ever talks to the source picked: when
 * that one is signed out, sync pauses and nothing is sent or deleted elsewhere.
 */
export function SettingsSyncSection() {
  const { settingsSync: sync, sources } = useShell();
  const { colors } = useTheme();
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState(false);
  const [asking, setAsking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [choosing, setChoosing] = useState<{ url: string; categories: SyncCategory[] } | null>(null);
  const resumed = useRef(false);
  const waiting = !!sync && sync.choice.on && !sync.choice.joined && !busy && !asking;
  const waitingOn = waiting && Object.values(sources.conns).some((c) => c.signedIn && c.source.url === sync.choice.through);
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
  const through = choice.on ? signedIn.find((c) => c.source.url === choice.through) : signedIn[0];
  const pausedName = choice.on && !through ? ((sources.list ?? []).find((x) => x.url === choice.through)?.name ?? choice.through) : "";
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
    // More than one source: ask which one, and what syncs, before anything is sent.
    if (signedIn.length > 1) return setChoosing({ url: "", categories: choice.categories });
    if (signedIn[0]) void start(signedIn[0].source.url);
  };
  const pick = (url: string) => {
    // Another source holds other settings: ask again whose to keep.
    if (url !== choice.through) void start(url);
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
  const stopEverywhere = () =>
    run(async () => {
      // Checked again now: the source picked, or nothing.
      const target = Object.values(sources.conns).find((c) => c.signedIn && c.source.url === choice.through);
      if (!target) throw new Error(`Sign in to ${pausedName || "the source"} again to delete its synced settings.`);
      await target.client.call("synced-settings-clear");
      sync.setChoice({ ...choice, on: false, joined: false });
      setConfirming(false);
    });
  return (
    <View>
      <SectionLabel>Settings sync</SectionLabel>
      <CellGroup>
        <Cell
          title="Sync this phone's settings"
          sub={
            signedIn.length === 0
              ? "Sign in to a source first: settings sync through a source you are signed in to."
              : "Your other phones and browsers that sync through the same source get the same settings."
          }
          right={
            <Switch
              value={choice.on}
              onChange={turn}
              disabled={signedIn.length === 0 || busy}
              label="Sync this phone's settings"
              testID="settings-sync"
            />
          }
        />
        {choice.on
          ? WHAT.map((w) => (
              <Cell
                key={w.category}
                title={w.title}
                sub={w.sub}
                right={
                  <Switch
                    value={choice.categories.includes(w.category)}
                    onChange={() => toggle(w.category)}
                    disabled={busy}
                    label={w.title}
                    testID={`sync-${w.category}`}
                  />
                }
              />
            ))
          : null}
      </CellGroup>
      {choice.on && signedIn.length > 1 ? (
        <Segmented<string>
          label="Sync through"
          options={signedIn.map((c) => ({ value: c.source.url, label: c.source.name }))}
          value={through?.source.url ?? ""}
          onChange={pick}
          testID="sync-through"
        />
      ) : null}
      {pausedName ? <Note tone="error">{`Sync paused: sign in to ${pausedName} again. Nothing syncs through another source.`}</Note> : null}
      <Note>
        {choice.on && through ? `Syncs through ${through.source.name}` : ""}
        {choice.on && through && choice.joined && sync.last
          ? `, ${timeAgo(sync.last) === "now" ? "just now" : `${timeAgo(sync.last)} ago`}. `
          : choice.on && through
            ? ". "
            : ""}
        Never synced: sign-ins, approvals and keys. A source that arrives by sync asks you to sign in. Any source you are signed in to can
        hold your settings, Cadenza Hosted included.
      </Note>
      {choice.on && through ? (
        <Button title="Stop and delete synced copy" onPress={() => setConfirming(true)} testID="sync-stop-everywhere" />
      ) : null}
      {pausedName ? (
        <Button title="Stop syncing on this phone" onPress={() => sync.setChoice({ ...choice, on: false })} testID="sync-stop-here" />
      ) : null}
      <Sheet visible={!!choosing} title="Turn on settings sync" onClose={() => setChoosing(null)} testID="sync-choose">
        <SectionLabel inSheet>Sync through</SectionLabel>
        <CellGroup>
          {signedIn.map((c) => (
            <SheetItem
              key={c.source.url}
              kind="radio"
              label={c.source.name}
              checked={choosing?.url === c.source.url}
              onPress={() => setChoosing((x) => x && { ...x, url: c.source.url })}
            />
          ))}
        </CellGroup>
        <SectionLabel inSheet>What syncs</SectionLabel>
        <CellGroup>
          {WHAT.map((w) => (
            <Cell
              key={w.category}
              title={w.title}
              sub={w.sub}
              right={
                <Switch
                  value={!!choosing?.categories.includes(w.category)}
                  onChange={(on) =>
                    setChoosing(
                      (x) => x && { ...x, categories: on ? [...x.categories, w.category] : x.categories.filter((y) => y !== w.category) },
                    )
                  }
                  label={w.title}
                  testID={`choose-${w.category}`}
                />
              }
            />
          ))}
        </CellGroup>
        <Button
          title="Turn on"
          kind="primary"
          disabled={!choosing?.url || !choosing.categories.length}
          busy={busy}
          onPress={() => {
            const c = choosing;
            setChoosing(null);
            if (c?.url) void start(c.url, c.categories);
          }}
          testID="sync-choose-on"
        />
      </Sheet>
      {error && !confirming ? <Note tone="error">{error}</Note> : null}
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
          {through?.source.name ?? "The source"} already has settings from your other devices. Sources are always combined: nothing is
          removed from either list.
        </Text>
        <View style={styles.actions}>
          <Button title="Use synced settings" kind="primary" busy={busy} onPress={() => void answer("theirs")} testID="sync-join-theirs" />
          <Button title="Use this device's settings" disabled={busy} onPress={() => void answer("mine")} testID="sync-join-mine" />
        </View>
      </Sheet>
      <ConfirmSheet
        visible={confirming}
        title={`Stop syncing and delete synced settings on ${through?.source.name ?? "the source"}?`}
        message={`This phone stops syncing and the synced copy on ${through?.source.name ?? "the source"} (${choice.through}) is deleted. Other phones and browsers keep their settings and save them again the next time they sync.`}
        confirmLabel="Stop and delete"
        cancelLabel="Keep syncing"
        danger
        busy={busy}
        error={error}
        onConfirm={() => void stopEverywhere()}
        onCancel={() => setConfirming(false)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  message: { fontSize: 15, lineHeight: 21, marginBottom: 16 },
  actions: { gap: 10 },
});
