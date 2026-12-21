import { useRef, useState } from "react";
import { Button, Dialog } from "@cadenza/ui-web";
import { copyKeysHint, copyText, selectText } from "../../app/clipboard.ts";

/** Recovery codes, shown once: each works once if you lose your passkeys. */
export function RecoveryCodesDialog({ codes, onClose }: { codes: string[]; onClose: () => void }) {
  const list = useRef<HTMLUListElement>(null);
  const [copied, setCopied] = useState<boolean | null>(null);
  const copy = async () => {
    const ok = await copyText(codes.join("\n"));
    setCopied(ok);
    if (!ok && list.current) selectText(list.current);
  };
  return (
    <Dialog title="Your recovery codes" onClose={onClose}>
      <p className="dlg-hint">
        Keep these somewhere safe, away from this device. Each one signs you in once if you lose your passkeys. They are shown only now.
      </p>
      <ul ref={list} className="codes set-box" aria-label="Recovery codes">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      {copied === false && (
        <p className="dlg-hint" role="status">
          The codes are selected. {copyKeysHint()}
        </p>
      )}
      <div className="dlg-actions">
        <Button onClick={() => void copy()}>{copied ? "Copied" : "Copy"}</Button>
        <Button variant="pri" onClick={onClose}>
          I saved them
        </Button>
      </div>
    </Dialog>
  );
}
