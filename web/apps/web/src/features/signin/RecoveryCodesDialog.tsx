/** Recovery codes, shown once: each works once if you lose your passkeys. */
export function RecoveryCodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  return (
    <div className="sheet" role="dialog" aria-modal="true" aria-labelledby="codes-title">
      <div className="sheet-body">
        <h2 id="codes-title">Your recovery codes</h2>
        <p className="small">
          Keep these somewhere safe, away from this device. Each one signs you in once if you lose your passkeys. They are shown only
          now.
        </p>
        <ul className="codes mono" aria-label="Recovery codes">
          {codes.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ul>
        <div className="row">
          <button onClick={() => void navigator.clipboard?.writeText(codes.join("\n"))}>Copy</button>
          <span className="spacer" />
          <button className="primary" onClick={onClose}>
            I saved them
          </button>
        </div>
      </div>
    </div>
  );
}
