// Account settings and the single-line reminder loaded after the library's first rows.
import { useEffect, useState } from "react";
import { pendingUsage, watchUsage, type UsageView } from "@cadenza/app-state";
import { useServices } from "./services.tsx";
import { Link } from "./router.tsx";

interface Props {
  brief?: boolean;
  refresh?: number;
  publicMode?: boolean;
  admin?: boolean;
}

export default function AccountUsage({ brief = false, refresh = 0, publicMode, admin }: Props) {
  const { client, sync } = useServices();
  const [usage, set] = useState<UsageView | null>();
  useEffect(() => {
    const watch = watchUsage(client, sync.onChange, set);
    window.addEventListener("online", watch.load);
    window.addEventListener("focus", watch.load);
    return () => {
      window.removeEventListener("focus", watch.load);
      window.removeEventListener("online", watch.load);
      watch.stop();
    };
  }, [client, sync, refresh]);
  const notice = usage?.notice;
  if (brief)
    return usage?.reminder ? (
      <Link className="lib-usage" to="/settings/account">
        {usage.reminder}
      </Link>
    ) : null;
  const other = usage?.other(publicMode, admin) ?? [];
  return (
    <section className="set-section" aria-labelledby="usage-title">
      <h2 id="usage-title">Usage</h2>
      <div className="set-cells">
        {(usage?.rows ?? pendingUsage).map(({ label, value, percent }) => (
          <div key={label} className="set-cell usage-row" title={label + ": " + value}>
            <span>{label}</span>
            <span className="muted">{value}</span>
            {percent !== null && (
              <div
                className="usage-track"
                role="meter"
                aria-label={label}
                aria-valuenow={Math.floor(percent)}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-valuetext={value}
              >
                <div style={{ width: `${percent}%` }} />
              </div>
            )}
          </div>
        ))}
      </div>
      {notice && (
        <p className="set-note usage-notice">
          <strong>{notice}</strong>
        </p>
      )}
      {usage === null && (
        <p className="set-hint" role="status">
          Usage unavailable
        </p>
      )}
      {usage && <p className="set-hint">{usage.hint}</p>}
      {other.length > 0 && (
        <details className="set-hint usage-other">
          <summary>Other limits</summary>
          <ul>
            {other.map((t) => (
              <li key={t}>{t}</li>
            ))}
          </ul>
        </details>
      )}
    </section>
  );
}
