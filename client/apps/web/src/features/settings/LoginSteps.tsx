/** Pair a CLI by hand: the installer and the `cadenza login` line for this source, each with a Copy button. */
import { PlainError } from "@cadenza/app-transport";
import { useEffect, useRef, useState } from "react";
import { askVersion, CLI_INSTALL, loginCommands } from "@cadenza/app-state";
import type { ServerAddress } from "@cadenza/app-transport/api";
import { Button, ErrorText } from "@cadenza/ui-web";
import { copyKeysHint } from "../../app/clipboard.ts";
import { useServices } from "../../app/services.tsx";
import { useCopy } from "../../app/useCopy.ts";

function CopyLine({ text, label }: { text: string; label: string }) {
  const line = useRef<HTMLElement>(null);
  const { copied, presses, copy } = useCopy(text, line);
  return (
    <>
      <div className="fld-row">
        <code ref={line} className="field mono set-code-line">
          {text}
        </code>
        <Button small aria-label={`Copy ${label}`} onClick={() => void copy()}>
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <p className="sr-only" role="status">
        <span key={presses}>{copied && "Copied"}</span>
      </p>
      <ErrorText key={presses} error={copied === false && new PlainError(`The line is selected. ${copyKeysHint()}`)} />
    </>
  );
}

export function LoginSteps() {
  const { client } = useServices();
  const url = client.baseUrl || location.origin;
  const [addresses, setAddresses] = useState<ServerAddress[]>([]);
  useEffect(() => {
    let live = true;
    askVersion(client).then(
      (v) => live && setAddresses(v.addresses ?? []),
      () => {},
    );
    return () => {
      live = false;
    };
  }, [client]);
  const lines = loginCommands(url, addresses);
  const windows = /Windows/.test(navigator.userAgent);
  return (
    <div className="set-login-steps">
      <p className="set-hint">1. On the computer where your agents work, install the CLI if it isn't there yet:</p>
      <CopyLine text={windows ? CLI_INSTALL.windows : CLI_INSTALL.unix} label="the install command" />
      <p className="set-hint">2. Run:</p>
      {lines.map((l) => (
        <div key={l.command}>
          {l.where && <p className="set-hint">{l.where}:</p>}
          <CopyLine text={l.command} label={l.command} />
        </div>
      ))}
      <p className="set-hint">
        3. It shows a code and its computer name. Approve it below. It opens a link too; on another computer, typing the code here is
        quicker, since the link first asks that browser to connect.
      </p>
    </div>
  );
}
