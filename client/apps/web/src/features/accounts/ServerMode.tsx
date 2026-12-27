import { useCallback, useEffect, useState } from "react";
import type { ServerMode as Mode } from "@cadenza/app-transport/api";
import { Confirm, ErrorText, Segmented } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";

const NOTES: Record<string, string> = {
  local:
    "Only you, from this computer and your network. You sign in with the password on this server; phones, browsers and CLIs join when you approve them under Settings → Clients. To add other people, switch to Public.",
  public: "Accounts for several people. You invite them, and each signs in. Serves public pages and the copies you send to people.",
};

const MODES = [
  { value: "local", label: "Local" },
  { value: "public", label: "Public" },
] as const;

/** With CADENZA_SIGNUP=open nobody needs an invite. */
const OPEN_NOTE =
  "Accounts for several people. Anyone who verifies an email address can create one, because the server has CADENZA_SIGNUP=open. Serves public pages and what you send to people.";

/** The mode decides who can reach and join the server, so ask before switching. CADENZA_MODE locks the choice. */
export function ServerMode({ onChange }: { onChange?: (mode: string) => void }) {
  const { client } = useServices();
  const [mode, setMode] = useState<Mode | null>(null);
  const [confirming, setConfirming] = useState("");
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
            <span className="set-tx">
              {pub ? "Public" : "Local"}
              <small>Set by CADENZA_MODE on the server.</small>
            </span>
          </div>
        </div>
      ) : (
        <Segmented label="Server mode" options={MODES} value={mode.mode} onChange={(next) => next !== mode.mode && setConfirming(next)} />
      )}
      <p className="set-note">{pub && mode.open_signup ? OPEN_NOTE : NOTES[mode.mode]}</p>
      {pub && mode.public_url && (
        <div className="set-cells set-after-note">
          <div className="set-cell">
            <span className="set-tx">
              Address<small className="mono">{mode.public_url}</small>
            </span>
          </div>
        </div>
      )}
      {confirming === "public" && (
        <Confirm
          title="Switch to Public mode?"
          confirmLabel="Switch to Public"
          onClose={() => setConfirming("")}
          onConfirm={() => change("public")}
        >
          <p>
            {mode.open_signup
              ? "Anyone who can open this server and verifies an email address can then create an account here, without an invite, because the server has CADENZA_SIGNUP=open. To let in only people you invite, take that setting out and restart the server first."
              : "Other people can then have accounts here: you invite them, and each signs in."}{" "}
            The server also serves public pages. You can switch back while yours is the only account.
          </p>
          {!mode.email && (
            <p>
              If you want to send email invitations, this server can&apos;t send any yet. After the switch, see Server admin → Invites for
              your options.
            </p>
          )}
        </Confirm>
      )}
      {confirming === "local" && (
        <Confirm
          title="Switch to Local mode?"
          confirmLabel="Switch to Local"
          danger
          onClose={() => setConfirming("")}
          onConfirm={() => change("local")}
        >
          <p>
            Local mode is for you alone, from this computer and your network. Invites stop; phones, browsers and CLIs still join when you
            approve them under Settings → Clients.
          </p>
        </Confirm>
      )}
    </section>
  );
}
