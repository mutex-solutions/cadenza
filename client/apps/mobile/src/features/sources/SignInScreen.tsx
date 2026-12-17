import { useCallback, useEffect, useRef, useState } from "react";
import { HOSTED_URL, checkServerUrl, type DeviceSignIn } from "@cadenza/app-state";
import { createClient } from "@cadenza/app-transport";
import { errorText } from "../../context";
import type { SourceToken } from "../../lib/sourceStore";
import { signInInBrowser } from "../../native/browserSignIn";
import { deviceName } from "../../native/deviceName";
import { BrowserStep } from "./BrowserStep";
import { ConnectScreen } from "./ConnectScreen";
import { DeviceWait } from "./DeviceWait";
import { PasswordStep } from "./PasswordStep";
import { WelcomeScreen } from "./WelcomeScreen";

/** A server that answered: where it is, how it signs in, and a note about the connection. */
interface Target {
  url: string;
  local: boolean;
  /** The server takes an owner password (v0.1, or a server that still offers it). */
  password: boolean;
  warning?: string;
}

type Step = "welcome" | "connect" | "next" | "password";

/**
 * Adding a source and signing in (R43, R51, R67), one step at a time: the
 * Welcome (first run, or Settings → Show the welcome again), Connect your
 * server, then one next step chosen by the server's mode: Local approves
 * this phone from a computer that already uses the server; Public continues
 * to the server's own sign-in in the browser. A server that takes a password
 * offers "Use a password instead".
 */
export function SignInScreen(props: {
  /** Start on the Welcome. */
  welcome?: boolean;
  /** Sign in to this address straight away (a known source, or the hosted one). */
  initialUrl?: string;
  onDone: (url: string, token: SourceToken) => Promise<void>;
  onCancel?: () => void;
  /** Do it later, on the Welcome. */
  onLater?: () => void;
}) {
  const { onDone } = props;
  const [step, setStep] = useState<Step>(props.welcome && !props.initialUrl ? "welcome" : "connect");
  // Where Back from the next step goes: the Welcome for the hosted option, else Connect.
  const [from, setFrom] = useState<"welcome" | "connect">("connect");
  const [target, setTarget] = useState<Target | null>(null);
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const alive = useRef(true);
  useEffect(
    () => () => {
      alive.current = false;
    },
    [],
  );

  const go = (next: Step) => {
    setError("");
    setStep(next);
  };

  const resolve = useCallback(async (address: string, origin: "welcome" | "connect") => {
    setError("");
    const check = checkServerUrl(address);
    if (!check.ok) return setError(check.error);
    setChecking(true);
    try {
      const found = await probe(check.url);
      if (!alive.current) return;
      setTarget({ ...found, warning: check.warning });
      setFrom(origin);
      setStep("next");
    } catch (err) {
      if (alive.current) setError(errorText(err));
    } finally {
      if (alive.current) setChecking(false);
    }
  }, []);

  useEffect(() => {
    if (props.initialUrl) void resolve(props.initialUrl, "connect");
    // Only the address the screen opened with is checked by itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- see above
  }, []);

  const finish = useCallback(
    async (url: string, token: SourceToken) => {
      try {
        await onDone(url, token);
      } catch (err) {
        if (alive.current) setError(errorText(err));
      }
    },
    [onDone],
  );

  const approved = useCallback(
    (s: DeviceSignIn) => {
      if (!target) return;
      void finish(
        target.url,
        s.deviceId ? { kind: "password", token: s.token, deviceId: s.deviceId } : { kind: "password", token: s.token },
      );
    },
    [target, finish],
  );

  async function run(how: () => Promise<SourceToken | null>) {
    if (!target) return;
    setError("");
    setBusy(true);
    try {
      const token = await how();
      if (token) await onDone(target.url, token);
    } catch (err) {
      if (alive.current) setError(errorText(err));
    } finally {
      if (alive.current) setBusy(false);
    }
  }

  const backFromConnect = props.welcome ? () => go("welcome") : props.onCancel;
  if (step === "welcome") {
    return (
      <WelcomeScreen
        busy={checking}
        error={error}
        onConnect={() => go("connect")}
        onHosted={() => void resolve(HOSTED_URL, "welcome")}
        onLater={() => props.onLater?.()}
      />
    );
  }
  if (step === "connect" || !target) {
    return (
      <ConnectScreen
        initialUrl={props.initialUrl}
        checking={checking}
        error={error}
        onSubmit={(address) => void resolve(address, "connect")}
        onBack={() => backFromConnect?.()}
      />
    );
  }
  const host = new URL(target.url).host;
  const toPassword = target.password ? () => go("password") : undefined;
  if (step === "password") {
    return (
      <PasswordStep
        host={host}
        busy={busy}
        error={error}
        onSubmit={(password) => void run(() => passwordLogin(target.url, password))}
        onBack={() => go("next")}
      />
    );
  }
  if (target.local) {
    return (
      <DeviceWait
        url={target.url}
        name={deviceName()}
        warning={target.warning}
        onApproved={approved}
        onCancel={() => go(from)}
        onPassword={toPassword}
      />
    );
  }
  return (
    <BrowserStep
      host={host}
      busy={busy}
      error={error}
      warning={target.warning}
      onContinue={() => void run(() => signInInBrowser(target.url))}
      onBack={() => go(from)}
      onPassword={toPassword}
    />
  );
}

/** Asks a server how it signs in: its mode (version), and whether it takes a password (sign-in methods). */
async function probe(url: string): Promise<Omit<Target, "warning">> {
  const client = createClient({ baseUrl: url, token: () => null });
  const v = await client.call("version");
  // A v0.1 server has no sign-in methods to ask about, only its password.
  const password = await client.call("signin-methods").then(
    (m) => m.password === true,
    () => true,
  );
  return { url, local: v.mode === "local", password };
}

/** A server's owner password: the session token it returns. */
async function passwordLogin(url: string, password: string): Promise<SourceToken> {
  const client = createClient({ baseUrl: url, token: () => null });
  const v = await client.call("version");
  if (v.setup_needed) throw new Error(`This server has no password yet. Open ${url} in a browser to set one, then sign in here.`);
  const out = await client.call("login", { body: { password } });
  return { kind: "password", token: out.token };
}
