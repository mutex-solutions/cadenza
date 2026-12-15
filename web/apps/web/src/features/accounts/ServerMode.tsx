import { useEffect, useState } from "react";
import type { ServerMode as Mode } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";
import { ErrorText } from "../../components/ErrorText.tsx";
import { useAction } from "../../lib/useAsync.ts";

const MODES = [
  ["local", "Local"],
  ["public", "Public"],
] as const;

const NOTES: Record<string, string> = {
  local: "No login. Only this computer and your network can reach it. Public links go through a share host.",
  public: "Login required. Serves public links and what you send to people.",
};

/** Settings → Server mode: Local or Public, locked when CADENZA_MODE sets it (R35). */
export function ServerMode({ canChange, onChange }: { canChange: boolean; onChange?: (mode: string) => void }) {
  const { client } = useServices();
  const [mode, setMode] = useState<Mode | null>(null);
  useEffect(() => {
    client.call("server-mode").then(setMode, () => undefined);
  }, [client]);
  const set = useAction(async (next: string) => {
    const out = await client.call("server-mode-set", { body: { mode: next } });
    setMode(out);
    onChange?.(out.mode);
  });
  if (!mode) return null;
  const disabled = mode.locked || !canChange || set.busy;
  return (
    <section className="panel" aria-labelledby="mode-title">
      <h2 id="mode-title">Server mode</h2>
      <div className="row" role="group" aria-label="Server mode">
        {MODES.map(([k, label]) => (
          <button
            key={k}
            className="choice"
            aria-pressed={mode.mode === k}
            disabled={disabled}
            onClick={() => mode.mode !== k && void set.run(k)}
          >
            {label}
          </button>
        ))}
      </div>
      <p className="small muted set-note">{NOTES[mode.mode] ?? ""}</p>
      {mode.locked && <p className="small muted">Set by CADENZA_MODE on the server.</p>}
      {mode.mode === "public" && mode.public_url && <p className="small mono">{mode.public_url}</p>}
      <ErrorText error={set.error} />
    </section>
  );
}
