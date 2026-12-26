import { useRef } from "react";
import { Button, Dialog } from "@cadenza/ui-web";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useCopy } from "../../app/useCopy.ts";

/** Recovery codes, shown once: each works once if you lose your passkeys. */
export function RecoveryCodesDialog({
  codes,
  onClose,
  beforeFirstPasskey,
}: {
  codes: string[];
  onClose: () => void;
  beforeFirstPasskey?: boolean;
}) {
  const list = useRef<HTMLUListElement>(null);
  const { copied, presses, copy } = useCopy(codes.join("\n"), list);
  return (
    <Dialog title="Your recovery codes" onClose={onClose}>
      <p className="dlg-hint">
        Keep these somewhere safe, away from this device. Each one signs you in once without a passkey. They are shown only now.
        {beforeFirstPasskey && " Adding your first passkey replaces these codes."}
      </p>
      <ul ref={list} className="codes set-box" aria-label="Recovery codes">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <p className={copied === false ? "dlg-hint" : "sr-only"} role="status">
        <span key={presses}>{copied === false ? `The codes are selected. ${copyKeysHint()}` : copied && "Copied"}</span>
      </p>
      <div className="dlg-actions">
        <Button onClick={() => void copy()}>{copied ? "Copied" : "Copy"}</Button>
        <Button variant="pri" onClick={onClose}>
          I saved them
        </Button>
      </div>
    </Dialog>
  );
}
