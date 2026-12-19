import { useEffect, useState } from "react";
import type { ServerMode as Mode } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, Segmented, useAction } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const MODES = [
  { value: "local", label: "Local" },
  { value: "public", label: "Public" },
] as const;

const NOTES: Record<string, string> = {
  local: "No login. Only this computer and your network can reach it. Public links go through a share host.",
  public: "Login required. Serves public links and what you send to people.",
};

/** Settings → Server mode: Local or Public, locked when CADENZA_MODE sets it (R35). */
export function ServerMode({ canChange, onChange }: { canChange: boolean; onChange?: (mode: string) => void }) {
  const { client } = useServices();
  const [mode, setMode] = useState<Mode | null>(null);
  const [confirming, setConfirming] = useState(false);
  useEffect(() => {
    client.call("server-mode").then(setMode, () => undefined);
  }, [client]);
  const change = async (next: string) => {
    const out = await client.call("server-mode-set", { body: { mode: next } });
    setMode(out);
    onChange?.(out.mode);
  };
  const set = useAction(change);
  if (!mode) return null;
  const disabled = mode.locked || !canChange || set.busy;
  const pick = (next: string) => {
    if (mode.mode === next || disabled) return;
    if (next === "local") setConfirming(true);
    else void set.run(next);
  };
  return (
    <section className="set-section" aria-labelledby="mode-title">
      <h2 id="mode-title" className="set-lbl">
        Server mode
      </h2>
      {mode.locked || !canChange ? (
        <ul className="set-cells">
          <li className="set-cell">
            <span className="set-tx">
              {mode.mode === "public" ? "Public" : "Local"}
              <small>{NOTES[mode.mode] ?? ""}</small>
            </span>
            {mode.locked && <small className="mono">set by CADENZA_MODE</small>}
          </li>
          {mode.mode === "public" && mode.public_url && (
            <li className="set-cell">
              <span className="set-tx">
                Address<small className="mono">{mode.public_url}</small>
              </span>
            </li>
          )}
        </ul>
      ) : (
        <>
          <Segmented label="Server mode" options={MODES} value={mode.mode as "local" | "public"} disabled={set.busy} onChange={pick} />
          <p className="set-note">{NOTES[mode.mode] ?? ""}</p>
          {mode.mode === "public" && mode.public_url && (
            <ul className="set-cells set-after-note">
              <li className="set-cell">
                <span className="set-tx">
                  Address<small className="mono">{mode.public_url}</small>
                </span>
              </li>
            </ul>
          )}
        </>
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
