import { useState } from "react";
import { View } from "react-native";
import { timeAgo } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText } from "../../context";
import { Button } from "../../ui/Button";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { ConfirmSheet } from "../../ui/ConfirmSheet";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";
import { Segmented } from "../../ui/Segmented";
import { Switch } from "../../ui/Switch";

/**
 * Settings → This phone → Settings sync (like VS Code's): off until
 * turned on; then appearance and the list of sources stay the same on every
 * phone and browser that syncs through the source chosen here.
 */
export function SettingsSyncSection() {
  const { settingsSync: sync, sources } = useShell();
  const [error, setError] = useState("");
  const [confirming, setConfirming] = useState(false);
  if (!sync) return null;
  const { choice } = sync;
  const signedIn = Object.values(sources.conns).filter((c) => c.signedIn);
  const through = signedIn.find((c) => c.source.url === choice.through) ?? signedIn[0];
  const turn = (on: boolean) => {
    setError("");
    sync.setChoice({ ...choice, on, through: choice.through || through?.source.url || "" });
  };
  const stopEverywhere = async () => {
    setError("");
    try {
      await through?.client.call("synced-settings-clear");
      sync.setChoice({ ...choice, on: false });
      setConfirming(false);
    } catch (e) {
      setError(errorText(e));
    }
  };
  return (
    <View>
      <SectionLabel>Settings sync</SectionLabel>
      <CellGroup>
        <Cell
          title="Sync this phone's settings"
          sub="Appearance and your list of sources stay the same on every phone and browser that syncs."
          right={
            <Switch
              value={choice.on}
              onChange={turn}
              disabled={signedIn.length === 0}
              label="Sync this phone's settings"
              testID="settings-sync"
            />
          }
        />
      </CellGroup>
      {choice.on && signedIn.length > 1 ? (
        <Segmented<string>
          label="Sync through"
          options={signedIn.map((c) => ({ value: c.source.url, label: c.source.name }))}
          value={through?.source.url ?? ""}
          onChange={(url) => sync.setChoice({ ...choice, through: url })}
          testID="sync-through"
        />
      ) : null}
      <Note>
        {choice.on && sync.last
          ? `Synced through ${through?.source.name ?? "a source"} ${timeAgo(sync.last) === "now" ? "just now" : `${timeAgo(sync.last)} ago`}. `
          : ""}
        Never synced: sign-ins, approvals and keys. A source that arrives by sync asks you to sign in. Notification choices are kept on each
        source, so every client signed in there already shares them.
      </Note>
      {choice.on ? (
        <Button title="Stop here and delete synced settings" onPress={() => setConfirming(true)} testID="sync-stop-everywhere" />
      ) : null}
      {error ? <Note tone="error">{error}</Note> : null}
      <ConfirmSheet
        visible={confirming}
        title="Stop syncing and delete synced settings?"
        message="This phone stops syncing and the synced copy is deleted. Other phones and browsers keep their settings and save them again the next time they sync."
        confirmLabel="Stop and delete"
        cancelLabel="Keep syncing"
        danger
        error={error}
        onConfirm={() => void stopEverywhere()}
        onCancel={() => setConfirming(false)}
      />
    </View>
  );
}
