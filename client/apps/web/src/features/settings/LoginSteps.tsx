/** Pair a CLI by hand: the installer and the `cadenza login` line for this source, each with a Copy button. */
import { useEffect, useRef, useState } from "react";
import { CLI_INSTALL, loginCommands } from "@cadenza/app-state";
import type { ServerAddress } from "@cadenza/app-transport/api";
import { Button, ErrorText, useAction } from "@cadenza/ui-web";
import { copyKeysHint, copyText, selectText } from "../../app/clipboard.ts";
import { useServices } from "../../app/services.tsx";

function CopyLine({ text, label }: { text: string; label: string }) {
  const [copied, setCopied] = useState(false);
  const line = useRef<HTMLElement>(null);
  const copy = useAction(async () => {
    if (await copyText(text)) return setCopied(true);
    if (line.current) selectText(line.current);
    throw new Error(`The line is selected. ${copyKeysHint()}`);
  });
  return (
    <>
      <div className="fld-row">
        <code ref={line} className="field mono set-code-line">
          {text}
        </code>
        <Button small aria-label={`Copy ${label}`} busy={copy.busy} onClick={() => void copy.run()}>
          {copied ? "Copied" : "Copy"}
        </Button>
      </div>
      <p className="sr-only" role="status">
        {copied && "Copied"}
      </p>
      <ErrorText error={copy.error} />
    </>
  );
}

export function LoginSteps() {
  const { client } = useServices();
  const url = client.baseUrl || location.origin;
  const [addresses, setAddresses] = useState<ServerAddress[]>([]);
  useEffect(() => {
    let live = true;
    client.call("version").then(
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
