/**
 * Signing this browser in with a code: it shows a code, a device that is already signed in approves it (Settings →
 * Clients, or `cadenza-server device approve <code>` in Local mode), and the poll signs it in.
 */
import { useEffect, useRef, useState } from "react";
import {
  DEVICE_POLL_MS,
  DeviceRefusedError,
  cancelApproval,
  newInstallId,
  refusalText,
  requestApproval,
  waitForApproval,
} from "@cadenza/app-state";
import type { DeviceRequestOutput } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";
import { Button, ErrorText, Icon, useAction } from "@cadenza/ui-web";
import { installPref, trustedDevicePref } from "../../app/prefs.ts";
import { Command } from "../../app/Command.tsx";
import { SpokenCode } from "../../app/SpokenCode.tsx";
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

/** This browser's id, made once and kept, so asking again replaces the request it made before. */
function installId(): string {
  if (!installPref.get()) installPref.set(newInstallId((n) => crypto.getRandomValues(new Uint8Array(n))));
  return installPref.get();
}

/** local: a Local mode server, where a trusted device approves; otherwise one signed in to the person's own account does. */
export function ConnectBrowser({ onDone, local }: { onDone: () => void; local: boolean }) {
  const { client } = useServices();
  const [req, setReq] = useState<DeviceRequestOutput | null>(null);
  const [refused, setRefused] = useState("");
  // The account this browser just joined (Public mode), shown before going on so a mix-up is seen at once.
  const [joined, setJoined] = useState("");
  const cancelled = useRef(false);
  // The request this browser is waiting on: backing out tells the server, so its code can't be approved later.
  const waiting = useRef<DeviceRequestOutput | null>(null);
  // Ends the pause between two polls, so Cancel takes effect at once.
  const wake = useRef(() => {});
  const pause = () =>
    new Promise<void>((resolve) => {
      const timer = setTimeout(resolve, DEVICE_POLL_MS);
      wake.current = () => {
        clearTimeout(timer);
        resolve();
      };
    });
  const backOut = () => {
    cancelled.current = true;
    if (waiting.current) void cancelApproval(client, waiting.current);
    waiting.current = null;
    wake.current();
  };
  const leave = useRef(backOut);
  leave.current = backOut;
  useEffect(() => () => leave.current(), []);
  // Not your account: sign this browser out of it again and start over.
  const signOut = useAction(async () => {
    await client.call("logout").catch(() => undefined);
    setJoined("");
  });
  const start = useAction(async () => {
    setRefused("");
    cancelled.current = false;
    const r = await requestApproval(client, { name: browserName(), installId: installId(), kind: "browser" });
    waiting.current = r;
    setReq(r);
    try {
      const signedIn = await waitForApproval(client, r, { cancelled: () => cancelled.current, sleep: pause });
      waiting.current = null;
      if (local) trustedDevicePref.set(signedIn.deviceId);
      if (signedIn.account) {
        setReq(null);
        setJoined(signedIn.account);
      } else onDone();
    } catch (e) {
      waiting.current = null;
      setReq(null);
      if (e instanceof DeviceRefusedError) {
        if (e.reason !== "cancelled") setRefused(refusalText(e.reason));
      } else throw e;
    }
  });
  if (joined)
    return (
      <div className="connect-browser">
        <p className="msg" role="status">
          <b>{S.onboarding.signedInAs(joined)}</b> {S.onboarding.signedInCheck}
        </p>
        <Button variant="pri" block onClick={onDone}>
          {S.onboarding.continue}
        </Button>
        <Button variant="link" busy={signOut.busy} onClick={() => void signOut.run()}>
          {S.onboarding.notYou}
        </Button>
      </div>
    );
  if (req)
    return (
      <div className="connect-browser">
        <p className="msg">
          {local ? "On a device that's already signed in" : "On a phone or browser that's signed in to your account"}, open Cadenza →
          Settings → Clients and approve <b>{browserName()}</b>
          {local ? ". Check it shows this code." : " with this code."}
        </p>
        <p className="ob-code">
          <span className="sr-only spelled">Code </span>
          <SpokenCode code={req.code} />
        </p>
        <p className="msg" role="status">
          Waiting for approval…
        </p>
        {local && (
          <div className="msg">
            <p>Or on the server&apos;s computer, as the account that runs it:</p>
            <p className="cmd-line">
              <Command>{`cadenza-server device approve ${req.code}`}</Command>
            </p>
            <p>
              With Docker, in the folder with the stack (<Command>~/cadenza</Command> after <Command>install-docker.sh</Command>):
            </p>
            <p className="cmd-line">
              <Command>{`docker compose exec cadenza /cadenza-server device approve ${req.code}`}</Command>
            </p>
          </div>
        )}
        <Button
          block
          onClick={() => {
            backOut();
            setReq(null);
          }}
        >
          Cancel
        </Button>
      </div>
    );
  return (
    <>
      {local ? (
        <>
          <p className="msg">Connect this browser with a code, approved on a device that's already signed in.</p>
          <Button variant="pri" block icon={<Icon name="link" size={18} />} busy={start.busy} onClick={() => void start.run()}>
            Connect this browser
          </Button>
        </>
      ) : (
        <Button variant="link" busy={start.busy} onClick={() => void start.run()}>
          Use a code from a signed-in device
        </Button>
      )}
      {refused && (
        <p className="error" role="alert">
          {refused}
        </p>
      )}
      <ErrorText error={start.error} />
    </>
  );
}
