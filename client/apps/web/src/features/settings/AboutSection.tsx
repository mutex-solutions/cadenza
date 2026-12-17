import { useEffect, useState } from "react";
import type { Version } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/** Settings → Server and About: where this server is, its version, what Cadenza is, and Sign out. */
export function AboutSection({ onLogout }: { onLogout: () => void }) {
  const { client } = useServices();
  const [version, setVersion] = useState<Version | null>(null);
  useEffect(() => {
    client.call("version").then(setVersion, () => undefined);
  }, [client]);
  return (
    <>
      <section className="set-section" aria-labelledby="set-server">
        <h2 id="set-server" className="set-lbl">
          Server
        </h2>
        <ul className="set-cells">
          <li className="set-cell">
            <span className="set-tx">
              Address<small className="mono">{window.location.host}</small>
            </span>
          </li>
          <li className="set-cell">
            <span className="set-tx">
              Version<small className="mono">{version ? `${version.server} · API ${version.api}` : "…"}</small>
            </span>
          </li>
          <li>
            <button type="button" className="set-cell set-add" onClick={onLogout}>
              Sign out
            </button>
          </li>
        </ul>
      </section>
      <section className="set-section" aria-labelledby="set-about">
        <h2 id="set-about" className="set-lbl">
          About
        </h2>
        <ul className="set-cells">
          <li className="set-cell">
            <span className="set-tx">
              Cadenza<small>A place to read what your agents make, and answer when they ask.</small>
            </span>
          </li>
          <li className="set-cell">
            <span className="set-tx">
              Made by<small>Mutex Solutions</small>
            </span>
          </li>
          <li className="set-cell">
            <span className="set-tx">
              License<small>Open source, Apache 2.0</small>
            </span>
          </li>
        </ul>
        <p className="set-note">© 2026 Mutex Solutions</p>
      </section>
    </>
  );
}
