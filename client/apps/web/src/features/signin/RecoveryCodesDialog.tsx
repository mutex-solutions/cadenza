import { Dialog } from "@cadenza/ui-web";

/** Recovery codes, shown once: each works once if you lose your passkeys. */
export function RecoveryCodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  return (
    <Dialog title="Your recovery codes" onClose={onClose}>
      <p className="small">
        Keep these somewhere safe, away from this device. Each one signs you in once if you lose your passkeys. They are shown only now.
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
    </Dialog>
  );
}
