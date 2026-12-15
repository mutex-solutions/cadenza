import { muteLine, type SettingsStore } from "@cadenza/app-state";
import type { Machine, Mute } from "@cadenza/app-transport/api";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";
import type { Say } from "./Notice.tsx";
import { Switch } from "./Switch.tsx";

/** Mute requests from a machine: its agents can't ask you for anything while it is on. */
export function MuteMachine({
  machine: m,
  mute,
  store,
  say,
}: {
  machine: Machine;
  mute: Mute | undefined;
  store: SettingsStore;
  say: Say;
}) {
  const toggle = useAction(async () => {
    if (mute) {
      await store.unmute(mute.id);
      say(`${m.name} can ask again`);
    } else {
      await store.muteMachine(m.id);
      say(`Muted requests from ${m.name}`);
    }
  });
  return (
    <div className="set-cells">
      <div className="set-cell">
        <span className="set-tx">
          Mute requests from {m.name}
          <small>{muteLine(!!mute)}</small>
          <ErrorText error={toggle.error} />
        </span>
        <Switch on={!!mute} label={`Mute requests from ${m.name}`} onToggle={() => void toggle.run()} disabled={toggle.busy} />
      </div>
    </div>
  );
}
