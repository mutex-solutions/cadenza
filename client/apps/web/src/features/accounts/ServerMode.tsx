import { useCallback, useEffect, useState } from "react";
import type { ServerMode as Mode } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, Segmented, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const NOTES: Record<string, string> = {
  local: "No login. Only this computer and your network can reach it. Public links go through a share host.",
  public: "Login required. Serves public links and what you send to people.",
};

const MODES = [
  { value: "local", label: "Local" },
  { value: "public", label: "Public" },
] as const;

/** Local turns off sign-in, so ask before switching. CADENZA_MODE locks the choice. */
export function ServerMode({ onChange }: { onChange?: (mode: string) => void }) {
  const { client } = useServices();
  const [mode, setMode] = useState<Mode | null>(null);
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState<unknown>(null);
  const load = useCallback(() => {
    setError(null);
    client.call("server-mode").then(setMode, setError);
  }, [client]);
  useEffect(load, [load]);
  const change = async (next: string) => {
    const out = await client.call("server-mode-set", { body: { mode: next } });
    setMode(out);
    onChange?.(out.mode);
  };
  const set = useAction(change);
  if (!mode) return <ErrorText error={error} onRetry={load} />;
  const pub = mode.mode === "public";

  return (
    <section className="set-section" aria-labelledby="mode-title">
      <h2 id="mode-title" className="set-lbl">
        Server mode
      </h2>
      {mode.locked ? (
        <div className="set-cells">
          <div className="set-cell">
            <span className="set-tx">{pub ? "Public" : "Local"}</span>
            <small className="mono">set by CADENZA_MODE</small>
          </div>
        </div>
      ) : (
        <Segmented
          label="Server mode"
          options={MODES}
          value={mode.mode}
          disabled={set.busy}
          onChange={(next) => next !== mode.mode && (next === "local" ? setConfirming(true) : void set.run(next))}
        />
      )}
      <p className="set-note">{NOTES[mode.mode]}</p>
      {pub && mode.public_url && (
        <div className="set-cells set-after-note">
          <div className="set-cell">
            <span className="set-tx">
              Address<small className="mono">{mode.public_url}</small>
            </span>
          </div>
        </div>
      )}
      <ErrorText error={set.error} />
      {confirming && (
        <Confirm
          title="Switch to Local mode?"
          confirmLabel="Switch to Local"
          danger
          onClose={() => setConfirming(false)}
          onConfirm={() => change("local")}
        >
          <p>Local mode turns off sign-in. Only this computer and your network can reach it. Public links go through a share host.</p>
        </Confirm>
      )}
    </section>
  );
}
