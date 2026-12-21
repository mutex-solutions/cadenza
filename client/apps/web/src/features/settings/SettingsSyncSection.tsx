/**
 * Settings → This browser → Settings sync: off until turned on; sign-ins never sync. The first time, when this server
 * already holds other settings, it asks whose to keep. Stopping deletes what the server keeps; other devices still on
 * send their settings again when they next sync.
 */
import { useState } from "react";
import { Button, Confirm, Dialog, SwitchRow, useAction } from "@cadenza/ui-web";
import { timeAgo, type JoinMode, type SyncCategory } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { join, setSyncChoice, turnOn, useSyncChoice } from "../../app/settingsSync.ts";
import type { Say } from "./Notice.tsx";

const WHAT: { category: SyncCategory; label: string; hint: string }[] = [
  { category: "appearance", label: "Appearance", hint: "Theme, style, colours, font and text size." },
  { category: "notifications", label: "Notifications", hint: "Which kinds notify you, private titles and quiet hours." },
];

export function SettingsSyncSection({ say }: { say: Say }) {
  const { client } = useServices();
  const { choice, last } = useSyncChoice();
  const [stopping, setStopping] = useState(false);
  const [asking, setAsking] = useState(false);
  const server = typeof location === "undefined" ? "this server" : location.host;
  const turn = useAction(async (on: boolean) => {
    if (!on) {
      setSyncChoice({ ...choice, on: false });
      return;
    }
    if (await turnOn(client)) setAsking(true);
  });
  const answer = useAction(async (mode: JoinMode) => {
    await join(client, mode);
    setAsking(false);
    say(mode === "theirs" ? "This browser now uses your synced settings" : "Your other devices will use this browser's settings");
  });
  const toggle = (c: SyncCategory) => {
    const adding = !choice.categories.includes(c);
    setSyncChoice({ ...choice, categories: adding ? [...choice.categories, c] : choice.categories.filter((x) => x !== c) });
    // A category turned back on asks again whose settings to keep.
    if (adding) void turn.run(true);
  };
  return (
    <section className="set-section" aria-labelledby="set-sync">
      <h2 id="set-sync" className="set-lbl">
        Settings sync
      </h2>
      <div className="set-cells">
        <SwitchRow
          label="Sync this browser's settings"
          hint={`Syncs through ${server}, the source this browser is signed in to. Your other phones and browsers that sync through it get the same settings.`}
          on={choice.on}
          disabled={turn.busy}
          onToggle={() => void turn.run(!choice.on)}
        />
        {choice.on &&
          WHAT.map((w) => (
            <SwitchRow
              key={w.category}
              label={w.label}
              hint={w.hint}
              on={choice.categories.includes(w.category)}
              onToggle={() => toggle(w.category)}
            />
          ))}
      </div>
      <p className="set-note">
        {choice.on && choice.joined && last
          ? `Synced through ${server} ${timeAgo(last) === "now" ? "just now" : `${timeAgo(last)} ago`}. `
          : ""}
        Never synced: sign-ins, approvals and keys. Each phone and browser signs in to each source itself. The phone app also syncs your
        list of sources, and can sync through any source it is signed in to, Cadenza Hosted included.
      </p>
      {choice.on && (
        <div className="btn-row">
          <Button onClick={() => setStopping(true)}>Stop here and delete synced settings</Button>
        </div>
      )}
      {asking && (
        <Dialog
          title="Which settings should this browser use?"
          onClose={() => {
            setAsking(false);
            setSyncChoice({ ...choice, on: false, joined: false });
          }}
        >
          <p className="dlg-hint">{server} already has settings from your other devices, and they differ from this browser's.</p>
          <div className="dlg-actions stack">
            <Button busy={answer.busy} onClick={() => void answer.run("mine")}>
              Use this device's settings
            </Button>
            <Button variant="pri" busy={answer.busy} onClick={() => void answer.run("theirs")}>
              Use the settings from your other devices
            </Button>
          </div>
        </Dialog>
      )}
      {stopping && (
        <Confirm
          title="Stop settings sync?"
          confirmLabel="Stop and delete"
          danger
          onClose={() => setStopping(false)}
          onConfirm={async () => {
            await client.call("synced-settings-clear");
            setSyncChoice({ ...choice, on: false, joined: false });
            say("Settings sync is off in this browser, and the synced settings are deleted");
          }}
        >
          <p>
            Sync turns off in this browser, and the settings kept on {server} are deleted. Your other phones and browsers keep their
            settings; any that still sync send their settings again the next time they sync, so turn it off there too.
          </p>
        </Confirm>
      )}
    </section>
  );
}
