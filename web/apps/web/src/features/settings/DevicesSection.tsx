/**
 * Settings → Your devices (Local mode, R67): each new browser or phone is
 * approved once from one you already trust. The server side of approving
 * arrives in its own update; until then the list shows this browser and the
 * connect button says it is coming.
 */
export function DevicesSection() {
  return (
    <section className="set-section" aria-labelledby="set-devices">
      <h2 id="set-devices" className="set-lbl">
        Your devices
      </h2>
      <ul className="set-cells">
        <li className="set-cell">
          <span className="set-tx">
            <span className="set-ink">This browser</span>
            <small>Signed in</small>
          </span>
        </li>
        <li className="set-cell set-coming">
          <span className="set-tx">
            <span className="set-ink">+ Connect a phone or browser</span>
            <small>Coming with the next server update: approve a new device by its code or a QR code.</small>
          </span>
        </li>
      </ul>
      <p className="set-note">Local mode has no accounts. Each new device is approved once from one you already trust.</p>
    </section>
  );
}
