/**
 * Local mode from another computer on the network: this browser shows a code, a device the owner already trusts
 * approves it (Settings → Clients or `cadenza-server device approve <code>`), and the poll signs it in.
 */
import { useEffect, useRef, useState } from "react";
import { DeviceRefusedError, refusalText, requestApproval, waitForApproval } from "@cadenza/app-state";
import type { DeviceRequestOutput } from "@cadenza/app-transport/api";
import { Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { trustedDevicePref } from "../../app/prefs.ts";
import { useServices } from "../../app/services.tsx";

/** "Chrome on macOS": how the owner sees this browser when approving it. */
function browserName(ua: string = navigator.userAgent): string {
  const browser = /Edg\//.test(ua)
    ? "Edge"
    : /Firefox\//.test(ua)
      ? "Firefox"
      : /Chrome\//.test(ua)
        ? "Chrome"
        : /Safari\//.test(ua)
          ? "Safari"
          : "A browser";
  const os = /Android/.test(ua)
    ? "Android"
    : /iPhone|iPad/.test(ua)
      ? "iOS"
      : /Mac OS X/.test(ua)
        ? "macOS"
        : /Windows/.test(ua)
          ? "Windows"
          : /Linux/.test(ua)
            ? "Linux"
            : "";
  return os ? `${browser} on ${os}` : browser;
}

export function ConnectBrowser({ onDone }: { onDone: () => void }) {
  const { client } = useServices();
  const [req, setReq] = useState<DeviceRequestOutput | null>(null);
  const [refused, setRefused] = useState("");
  const cancelled = useRef(false);
  useEffect(
    () => () => {
      cancelled.current = true;
    },
    [],
  );
  const start = useAction(async () => {
    setRefused("");
    cancelled.current = false;
    const r = await requestApproval(client, browserName(), "browser");
    setReq(r);
    try {
      const signedIn = await waitForApproval(client, r, { cancelled: () => cancelled.current });
      trustedDevicePref.set(signedIn.deviceId);
      onDone();
    } catch (e) {
      setReq(null);
      if (e instanceof DeviceRefusedError) {
        if (e.reason !== "cancelled") setRefused(refusalText(e.reason));
      } else throw e;
    }
  });
  if (req)
    return (
      <div className="connect-browser">
        <p className="msg">
          On a device that's already signed in, open Cadenza → Settings → Clients and approve <b>{browserName()}</b>. Check it shows this
          code.
        </p>
        <p className="ob-code" aria-label={`Code ${req.code}`}>
          {req.code}
        </p>
        <p className="msg" role="status">
          Waiting for approval…
        </p>
        <p className="msg">
          Or on the server's computer, as the account that runs it: <span className="mono">cadenza-server device approve {req.code}</span>{" "}
          (Docker: run it inside the container).
        </p>
        <Button
          block
          onClick={() => {
            cancelled.current = true;
            setReq(null);
          }}
        >
          Cancel
        </Button>
      </div>
    );
  return (
    <>
      <p className="msg">Connect this browser with a code, approved on a device that's already signed in.</p>
      <Button variant="pri" block icon={<Icon name="link" size={18} />} busy={start.busy} onClick={() => void start.run()}>
        Connect this browser
      </Button>
      {refused && (
        <p className="error" role="alert">
          {refused}
        </p>
      )}
      <ErrorText error={start.error} />
    </>
  );
}
