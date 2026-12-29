import { useCallback, useEffect, useRef, useState } from "react";
import { HOSTED_URL, capabilitiesOf, checkServerUrl, readVersion, signInTitle, tokenLife, type DeviceSignIn } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { S } from "@cadenza/strings";
import { NO_ALSO, type Also } from "../../app/useAlso";
import { errorText } from "../../context";
import { addressNow, isItsHttps } from "../../lib/addressNow";
import { SentAway } from "../../lib/homeFetch";
import { signInClient } from "../../lib/signInClient";
import type { SourceToken } from "../../lib/sourceStore";
import { signInInBrowser } from "../../native/browserSignIn";
import { newAppKey } from "../../native/appKey";
import { deviceName } from "../../native/deviceName";
import { AlsoUse } from "./AlsoUse";
import { BrowserStep } from "./BrowserStep";
import { ConnectScreen } from "./ConnectScreen";
import { DeviceWait } from "./DeviceWait";
import { EmailCodeStep, type CodeSent } from "./EmailCodeStep";
import { PasswordStep } from "./PasswordStep";
import { WelcomeScreen } from "./WelcomeScreen";

/** A server that answered: where it is, how it signs in, and a note about the connection. */
interface Target extends Server {
  route?: Route;
  warning?: string;
  /** The address the person gave, when the server is at another host by now. */
  asked?: string;
}

interface Server {
  url: string;
  local: boolean;
  /** A Public source: it can hold the public links another source publishes. */
  public: boolean;
  /** The server takes an owner password (v0.1, or a server that still offers it). */
  password: boolean;
  /** The server emails sign-in codes. */
  email: boolean;
  /** Anyone can create an account here (open sign-up), so the steps say so. */
  signup: "open" | "invite";
  /** Open sign-up with terms: the version an email sign-in accepts, and where to read them. */
  terms?: { version: string; url: string };
}

const UNREACHED = "Couldn't reach this server. Check the address and try again.";

/** Where the screen starts: a server the person chose (a known source, the hosted one) or one a link named. */
export interface StartAt {
  url: string;
  /** Chosen in the app: checked straight away. A link's address waits for Continue. */
  trusted: boolean;
}

type Step = "welcome" | "connect" | "next" | "password" | "email" | "code";

/** The password was right, but the account also has a passkey: the browser sign-in finishes it. */
class PasskeyNeeded extends Error {}

/**
 * Adding a source and signing in, one step at a time: Welcome, Connect your server, then the step the server's mode
 * needs (approve this phone, browser sign-in, emailed code, a code from a signed-in device, or password). That step
 * also offers what else to use the source for: settings sync, and public links on a Public source.
 *
 * Every check and sign-in is an attempt with an id; changing step, Back and Cancel end it, and anything it answers
 * later is dropped, so a slow server can't reopen a step or save a source the person left.
 */
export function SignInScreen(props: {
  /** Start on the Welcome. */
  welcome?: boolean;
  start?: StartAt;
  onDone: (url: string, token: SourceToken, also: Also, asked?: string) => Promise<void>;
  /** The names of the signed-in Local sources that can publish their public links on a Public source. */
  publishers?: string[];
  onCancel?: () => void;
  /** Not now, on the Welcome. */
  onLater?: () => void;
  /** A source whose server has Cadenza Hosted turned off: the Welcome doesn't offer it. */
  hostedOffBy?: string;
}) {
  const { onDone: finish, start } = props;
  const [step, setStep] = useState<Step>(props.welcome && !start ? "welcome" : "connect");
  // Where Back from the next step goes: the Welcome for the hosted option, else Connect.
  const [from, setFrom] = useState<"welcome" | "connect">("connect");
  const [target, setTarget] = useState<Target | null>(null);
  const [also, setAlso] = useState<Also>(NO_ALSO);
  const onDone = useCallback(
    (to: Target, token: SourceToken) => {
      const at = to.route?.current ?? to;
      return finish(at.url, token, also, ...(at.asked ? [at.asked] : []));
    },
    [finish, also],
  );
  const [checking, setChecking] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const alive = useRef(true);
  // The key the emailed-code sign-in is bound to: new for each visit to that step, kept for Resend.
  const appKey = useRef("");
  const attempt = useRef(0);
  // The attempt that opened the current next step; an approval counts only for it.
  const nextAttempt = useRef(0);
  const working = useRef(false);
  useEffect(
    () => () => {
      alive.current = false;
    },
    [],
  );

  const begin = () => ++attempt.current;
  const live = (id: number) => alive.current && id === attempt.current;

  /** Moves to a step, ending whatever was in flight. */
  const go = (next: Step, message = "") => {
    begin();
    working.current = false;
    setChecking(false);
    setBusy(false);
    setError(message);
    setStep(next);
  };

  const resolve = useCallback(async (address: string, origin: "welcome" | "connect") => {
    if (working.current) return; // a second Return or tap while checking
    setError("");
    const check = checkServerUrl(address);
    if (!check.ok) return setError(check.error);
    const id = begin();
    working.current = true;
    setChecking(true);
    try {
      const found = await probe(check.url);
      if (!live(id)) return;
      nextAttempt.current = id;
      const moved = (next: Target) => setTarget((old) => (old?.route === next.route ? next : old));
      setTarget(targetAt(check.url, found, moved, () => attempt.current, live));
      setAlso(NO_ALSO);
      setFrom(origin);
      setStep("next");
    } catch (err) {
      if (live(id)) setError(errorText(err, UNREACHED));
    } finally {
      if (live(id)) {
        working.current = false;
        setChecking(false);
      }
    }
  }, []);

  useEffect(() => {
    if (start?.trusted) void resolve(start.url, "connect");
    // Only the address the screen opened with is checked by itself.
    // eslint-disable-next-line react-hooks/exhaustive-deps -- see above
  }, []);

  /** Saves an approved phone; throws so Approve this phone can say what failed and offer to try again. */
  const approved = useCallback(
    async (s: DeviceSignIn) => {
      const id = nextAttempt.current;
      if (!target || !live(id)) return;
      // A Public mode server signs the phone in like the browser sign-in does, with tokens it renews.
      if (s.refreshToken) {
        return onDone(target, { kind: "app", access: s.token, refresh: s.refreshToken, expiresAt: s.expiresAt ?? 0, lasts: s.lasts });
      }
      await onDone(target, s.deviceId ? { kind: "password", token: s.token, deviceId: s.deviceId } : { kind: "password", token: s.token });
    },
    [target, onDone],
  );

  async function run(how: (url: string) => Promise<SourceToken | null>) {
    if (!target || working.current) return;
    const id = begin();
    working.current = true;
    setError("");
    setBusy(true);
    try {
      const url = target.route ? await target.route.check(step) : target.url;
      if (!live(id)) return;
      const token = await how(url);
      if (token && live(id)) await onDone(target, token);
    } catch (err) {
      if (!live(id)) return;
      if (err instanceof PasskeyNeeded) {
        setTarget({ ...target, ...target.route?.current, local: false, password: false, email: false });
        nextAttempt.current = attempt.current + 1;
        go("next", S.onboarding.passkeyToo);
        return;
      }
      setError(errorText(err, "Couldn't sign in. Try again."));
    } finally {
      if (live(id)) {
        working.current = false;
        setBusy(false);
      }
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
        hostedOffBy={props.hostedOffBy}
        onLater={() => props.onLater?.()}
      />
    );
  }
  if (step === "connect" || !target) {
    return (
      <ConnectScreen
        initialUrl={start?.url}
        discover={!start}
        note={start ? (start.trusted ? undefined : S.onboarding.linkNote(hostOf(start.url))) : S.onboarding.lanNote}
        checking={checking}
        error={error}
        onSubmit={(address) => void resolve(address, "connect")}
        onBack={() => {
          begin();
          working.current = false;
          backFromConnect?.();
        }}
      />
    );
  }
  const host = new URL(target.url).host;
  const toPassword = target.password ? () => go("password") : undefined;
  const toEmail = target.email
    ? () => {
        appKey.current = newAppKey();
        go("email");
      }
    : undefined;
  const toNext = () => {
    nextAttempt.current = attempt.current + 1;
    go("next");
  };
  if (step === "email") {
    return (
      <EmailCodeStep
        host={host}
        title={target.signup === "open" ? signInTitle(target, host) : undefined}
        terms={target.terms}
        busy={busy}
        error={error}
        onSend={async (email) => {
          const id = attempt.current;
          const url = target.route ? await target.route.check("email") : target.url;
          if (!live(id)) return null;
          const sent = await askCode(url, email, appKey.current, target.terms?.version);
          if (!live(id)) return null;
          if (sent) return sent;
          // A server that answered with no attempt can't sign the app in by code: use the browser.
          setTarget({ ...target, ...target.route?.current, email: false });
          nextAttempt.current = attempt.current + 1;
          go("next", S.onboarding.noEmailCode);
          return null;
        }}
        onSubmit={(attemptId, code) => void run((url) => codeLogin(url, attemptId, code, appKey.current))}
        onBack={toNext}
      />
    );
  }
  if (step === "password") {
    return (
      <PasswordStep
        host={host}
        busy={busy}
        error={error}
        onSubmit={(password) => void run((url) => passwordLogin(url, password))}
        onBack={toNext}
      />
    );
  }
  const extra = <AlsoUse host={host} value={also} onChange={setAlso} publishers={target.public ? (props.publishers ?? []) : []} />;
  if (target.local || step === "code") {
    return (
      <DeviceWait
        key={nextAttempt.current}
        url={target.route?.start ?? target.url}
        route={target.route}
        name={deviceName()}
        account={!target.local}
        warning={target.warning}
        extra={target.local ? extra : undefined}
        onApproved={approved}
        onCancel={target.local ? () => go(from) : toNext}
        onPassword={target.local ? toPassword : undefined}
      />
    );
  }
  return (
    <BrowserStep
      host={host}
      title={signInTitle(target, host)}
      busy={busy}
      error={error}
      warning={target.warning}
      extra={extra}
      onContinue={() => void run((url) => (target.route ? signInInBrowser(url, target.route.check) : signInInBrowser(url)))}
      onBack={() => go(from)}
      onPassword={toPassword}
      onEmail={toEmail}
      onCode={() => {
        nextAttempt.current = attempt.current + 1;
        go("code");
      }}
    />
  );
}

function targetAt(url: string, found: Server, changed: (to: Target) => void, attempt: () => number, live: (id: number) => boolean): Target {
  const at = checkServerUrl(found.url);
  const { host } = new URL(found.url);
  const moved = host !== new URL(url).host;
  const said = [moved && S.onboarding.nowAt(host), at.ok && at.warning].filter(Boolean).join(" ");
  const to: Target = { ...found, warning: said || undefined, asked: moved ? url : undefined };
  return to.url.startsWith("http:") ? { ...to, route: routeFrom(to, changed, attempt, live) } : to;
}

/** Keep a single destination for the whole sign-in, including an approval already waiting for its answer. */
interface Route {
  start: string;
  current: Target;
  check: (step?: Step) => Promise<string>;
}

function routeFrom(start: Target, changed: (to: Target) => void, attempt: () => number, live: (id: number) => boolean): Route {
  const route: Route = {
    start: start.url,
    current: start,
    async check(step) {
      const { url } = route.current;
      if (url !== start.url) return url;
      const id = attempt();
      try {
        await readVersion(signInClient(url));
        return url;
      } catch (err) {
        if (!(err instanceof SentAway) || !isItsHttps(url, err.to.href)) throw err;
        // Unlike the first look, this check happens after the person has chosen a server.
        const now = await addressNow(url, (input, init) => {
          if (new URL(String(input)).hostname !== new URL(url).hostname) throw err;
          return globalThis.fetch(input, init);
        });
        if (!now || !isItsHttps(url, now)) throw err;
        const found = await probeHere(now);
        if (!live(id) || found.local !== start.local || (step === "password" && !found.password) || (step === "email" && !found.email))
          throw err;
        const asked = start.asked ?? (new URL(now).host !== new URL(url).host ? url : undefined);
        // At https the note about an unencrypted connection no longer holds, on whichever step the person goes on.
        route.current = { ...found, asked, warning: undefined };
        changed({ ...route.current, route });
        return now;
      }
    },
  };
  return route;
}

async function probe(url: string): Promise<Server> {
  try {
    return await probeHere(url);
  } catch (err) {
    if (!(err instanceof SentAway)) throw err;
    const now = await addressNow(url);
    if (!now || now === url) throw new PlainError(UNREACHED);
    return probeHere(now);
  }
}

/** Only a server too old to have sign-in methods (404) is assumed to take its v0.1 password. */
async function probeHere(url: string): Promise<Server> {
  const client = signInClient(url);
  const v = await readVersion(client);
  const methods = await client.call("signin-methods").then(
    (m: unknown) => {
      const ok = typeof m === "object" && m !== null;
      return {
        password: ok && (m as { password?: unknown }).password === true,
        email: ok && (m as { email_code?: unknown }).email_code === true,
      };
    },
    (err: unknown) => {
      if (err instanceof SentAway) throw err;
      return { password: err instanceof ApiError && err.status === 404, email: false };
    },
  );
  const caps = capabilitiesOf(v);
  return {
    url,
    local: v.mode === "local",
    public: v.mode === "public",
    ...methods,
    signup: caps.signup,
    ...(caps.termsVersion ? { terms: { version: caps.termsVersion, url: caps.termsUrl } } : {}),
  };
}

/** Asks a server to email a sign-in code bound to the app's key; null when the server answered with no attempt. */
async function askCode(url: string, email: string, key: string, terms?: string): Promise<CodeSent | null> {
  const client = signInClient(url);
  // Open sign-up with terms: every caller accepts them, so the answer never says whether the address has an account.
  const body = terms ? { email, app_key: key, accept_terms: terms } : { email, app_key: key };
  const out = (await client.call("email-link", { body })) as Partial<{ attempt: string; resend_in: number }> | undefined;
  if (!out?.attempt) return null;
  return { attempt: out.attempt, resendIn: out.resend_in ?? 30 };
}

/** Signs this app in with an emailed code, the attempt it was sent for and the app's key. */
async function codeLogin(url: string, attempt: string, code: string, key: string): Promise<SourceToken> {
  const client = signInClient(url);
  const out = await client.call("app-token", { body: { grant: "email_code", attempt, code, device_name: deviceName(), app_key: key } });
  return { kind: "app", access: out.access_token, refresh: out.refresh_token, ...tokenLife(out, client.baseUrl) };
}

/** The host a link names, as the person should check it. */
function hostOf(address: string): string {
  const check = checkServerUrl(address);
  return check.ok ? new URL(check.url).host : address;
}

/** A server's owner password: the session token it returns. */
async function passwordLogin(url: string, password: string): Promise<SourceToken> {
  const client = signInClient(url);
  const v = await readVersion(client);
  if (v.setup_needed) throw new PlainError(`This server has no password yet. Open ${url} in a browser to set one, then sign in here.`);
  const out = await client.call("login", { body: { password, device_name: deviceName() } });
  if (out.second_factor) throw new PasskeyNeeded(S.onboarding.passkeyToo);
  if (!out.token) throw new PlainError("The server didn't sign you in. Try again, or continue in the browser.");
  return { kind: "password", token: out.token };
}
