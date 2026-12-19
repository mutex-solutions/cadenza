import { ErrorText } from "@cadenza/ui-web";
import { ServerMode } from "./ServerMode.tsx";
import { useAdminVersion } from "./useAdminVersion.ts";

function ValueRow({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <li className="set-cell">
      <span className="set-tx">
        <span className="set-ink">{label}</span>
      </span>
      <span className={`adm-value${mono ? " mono" : ""}`}>{value}</span>
    </li>
  );
}

/** Admin → Server: the mode and the server's advertised configuration. */
export function ServerSection({ onModeChange }: { onModeChange: () => void }) {
  const { version, error, reload } = useAdminVersion();
  // TODO(server): add health and default limits when admin-status is generated.
  return (
    <>
      <ServerMode
        onChange={() => {
          reload();
          onModeChange();
        }}
      />
      <section className="set-section" aria-labelledby="about-server-title">
        <h2 id="about-server-title" className="set-lbl">
          This server
        </h2>
        <ErrorText error={error} onRetry={reload} />
        {version && (
          <ul className="set-cells">
            <ValueRow label="Version" value={version.server} mono />
            {version.signup && <ValueRow label="Sign-up" value={version.signup === "open" ? "Open" : "Invite only"} />}
            <ValueRow label="Other servers in this web app" value={version.web_sources ? "On" : "Off"} />
          </ul>
        )}
      </section>
    </>
  );
}
