/**
 * Settings → This browser → Settings sync (round 1, like VS Code's): off
 * until turned on; this browser's appearance then stays the same as every
 * phone and browser that syncs through this server. Sign-ins never sync.
 */
import { Button, SwitchRow, useAction } from "@cadenza/ui-web";
import { timeAgo } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { setSyncChoice, syncNow, useSyncChoice } from "../../app/settingsSync.ts";

export function SettingsSyncSection() {
  const { client } = useServices();
  const { choice, last } = useSyncChoice();
  const turn = useAction(async (on: boolean) => {
    setSyncChoice({ ...choice, on });
    if (on) await syncNow(client);
  });
  const clear = useAction(async () => {
    await client.call("synced-settings-clear");
    setSyncChoice({ ...choice, on: false });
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
          <Button onClick={() => void clear.run()} busy={clear.busy}>
            Stop everywhere and delete synced settings
          </Button>
        </div>
      )}
    </section>
  );
}
