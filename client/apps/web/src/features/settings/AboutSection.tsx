import type { Version } from "@cadenza/app-transport/api";
import { Icon } from "@cadenza/ui-web";
import { Link } from "../../app/router.tsx";
import { useAskSignOut } from "../../app/useAskSignOut.tsx";

/** Settings → Server and About: where this server is, its version, what Cadenza is, and Sign out. */
export function AboutSection({ version, onLogout }: { version: Version | null; onLogout: () => void }) {
  const signOut = useAskSignOut(onLogout);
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
            <button type="button" className="set-cell set-add" onClick={signOut.ask}>
              Sign out
            </button>
          </li>
        </ul>
        {signOut.question}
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
          <li>
            <Link to="/settings/licences" className="set-cell">
              <span className="set-tx">
                <span className="set-ink">Open-source licences</span>
                <small>The software and fonts in Cadenza</small>
              </span>
              <span className="set-chev" aria-hidden="true">
                <Icon name="chev" size={18} />
              </span>
            </Link>
          </li>
        </ul>
        <p className="set-note">© 2026 Mutex Solutions</p>
      </section>
    </>
  );
}
