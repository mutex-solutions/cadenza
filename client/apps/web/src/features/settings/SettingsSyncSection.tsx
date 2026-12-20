/**
 * Settings → This browser → Settings sync (like VS Code's): off until turned
 * on; this browser's appearance then stays the same as every phone and
 * browser that syncs through this server. Sign-ins never sync. Stopping turns
 * sync off here and deletes what the server keeps; other devices keep their
 * own switch, so any still on send their settings again when they next sync.
 */
import { useState } from "react";
import { Button, Confirm, SwitchRow, useAction } from "@cadenza/ui-web";
import { timeAgo } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { setSyncChoice, syncNow, useSyncChoice } from "../../app/settingsSync.ts";
import type { Say } from "./Notice.tsx";

export function SettingsSyncSection({ say }: { say: Say }) {
  const { client } = useServices();
  const { choice, last } = useSyncChoice();
  const [stopping, setStopping] = useState(false);
  const turn = useAction(async (on: boolean) => {
    setSyncChoice({ ...choice, on });
    if (on) await syncNow(client);
  });
  return (
    <section className="set-section" aria-labelledby="set-sync">
      <h2 id="set-sync" className="set-lbl">
        Settings sync
      </h2>
      <div className="set-cells">
        <SwitchRow
          label="Sync this browser's settings"
          hint="Appearance and text size stay the same on every phone and browser that syncs through this server."
          on={choice.on}
          onToggle={() => void turn.run(!choice.on)}
        />
      </div>
      <p className="set-note">
        {choice.on && last ? `Last synced ${timeAgo(last) === "now" ? "just now" : `${timeAgo(last)} ago`}. ` : ""}
        Never synced: sign-ins, approvals and keys. Each phone and browser signs in to each source itself. Notification choices are kept on
        the server, so every client signed in to it already shares them.
      </p>
      {choice.on && (
        <div className="btn-row">
          <Button onClick={() => setStopping(true)}>Stop here and delete synced settings</Button>
        </div>
      )}
      {stopping && (
        <Confirm
          title="Stop settings sync?"
          confirmLabel="Stop and delete"
          danger
          onClose={() => setStopping(false)}
          onConfirm={async () => {
            await client.call("synced-settings-clear");
            setSyncChoice({ ...choice, on: false });
            say("Settings sync is off in this browser, and the synced settings are deleted");
          }}
        >
          <p>
            Sync turns off in this browser, and the settings kept on this server are deleted. Your other phones and browsers keep how they
            look; any that still sync send their settings again the next time they sync, so turn it off there too.
          </p>
        </Confirm>
      )}
    </section>
  );
}
