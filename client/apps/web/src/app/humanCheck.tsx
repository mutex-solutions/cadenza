/** Cloudflare Turnstile on the public forms, only when the server asks for it (version.turnstile_site_key). */
import { useCallback, useEffect, useRef, useState, type ReactNode, type RefObject } from "react";
import { ApiError, type Client } from "@cadenza/app-transport";
import { useServices } from "./services.tsx";

const SCRIPT = "https://challenges.cloudflare.com/turnstile/v0/api.js?render=explicit";

interface TurnstileApi {
  render(el: HTMLElement, o: Record<string, unknown>): string;
  reset(id: string): void;
  remove(id: string): void;
}

declare global {
  interface Window {
    turnstile?: TurnstileApi;
  }
}

/** Where finding out about the check stands: still asking, not used, used, or the server couldn't be asked. */
export type HumanCheckState = "loading" | "off" | "on" | "failed";

// Only answers are kept: a request that couldn't reach the server is asked again on retry.
const siteKeys = new WeakMap<Client, Promise<string>>();

/**
 * The server's Turnstile site key ("" when it has none), asked once per
 * client. It rejects only when the server can't be reached or fails (5xx);
 * any other answer means a server without the check.
 */
function siteKeyOf(client: Client): Promise<string> {
  let p = siteKeys.get(client);
  if (!p) {
    p = client.call("version").then(
      (v) => v.turnstile_site_key ?? "",
      (e: unknown) => {
        if (e instanceof ApiError && !e.offline && e.status < 500) return "";
        siteKeys.delete(client);
        throw e;
      },
    );
    siteKeys.set(client, p);
  }
  return p;
}

let loading: Promise<TurnstileApi> | undefined;

/** Turnstile's script, loaded once; a failed load is tried again next time. */
function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  loading ??= new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = SCRIPT;
    s.async = true;
    s.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error("Turnstile didn't load")));
    s.onerror = () => {
      loading = undefined;
      s.remove();
      reject(new Error("The check that you're a person didn't load."));
    };
    document.head.appendChild(s);
  });
  return loading;
}

/** The app's light or dark mode right now (Settings → Appearance or the device), for the widget's theme. */
function appTheme(): "light" | "dark" {
  return document.documentElement.getAttribute("data-mode") === "dark" ? "dark" : "light";
}

/** Follows the app's light or dark mode, so the widget is drawn again when it changes. */
function useAppTheme(): "light" | "dark" {
  const [theme, setTheme] = useState(appTheme);
  useEffect(() => {
    const watch = new MutationObserver(() => setTheme(appTheme()));
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ["data-mode"] });
    return () => watch.disconnect();
  }, []);
  return theme;
}

/** What the form shows while a send waits for the check. */
export const CHECKING = "Checking…";

/** A send stopped because the check failed; the check says why itself, with Try again (F-17). */
class HumanCheckStopped extends Error {}

interface Waiter {
  resolve: (t: string | undefined) => void;
  reject: (e: Error) => void;
}

/**
 * The human check for one form. The widget stays out of sight unless
 * Turnstile needs a click (interaction-only), is as wide as the form's fields
 * and follows the app's theme. The form's button is never disabled for it:
 * `ready()` gives the token, waiting for it when the check is still running
 * (the button says CHECKING meanwhile), so a press sends as soon as the check
 * passes. Errors and timeouts show in the app's own words with Try again.
 * Each token works once: call reset after sending it.
 */
export function useHumanCheck(action: string): {
  state: HumanCheckState;
  needed: boolean;
  token?: string;
  /** True while a send waits for the check. */
  checking: boolean;
  /** The token to send (undefined on a server without the check), once there is one. */
  ready: () => Promise<string | undefined>;
  widget: ReactNode;
  reset: () => void;
  /** The form's own error to show: none when the send stopped for the check, which shows its problem itself. */
  formError: (e: unknown) => unknown;
} {
  const { client } = useServices();
  const theme = useAppTheme();
  const [state, setState] = useState<HumanCheckState>("loading");
  const [siteKey, setSiteKey] = useState("");
  const [token, setToken] = useState<string>();
  const [error, setError] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const [checking, setChecking] = useState(false);
  const el = useRef<HTMLDivElement>(null);
  const id = useRef<string>(undefined);
  const live = useRef({ state: "loading" as HumanCheckState, token: undefined as string | undefined, failed: false });
  const waiters = useRef<Waiter[]>([]);
  const flush = useCallback((t: string | undefined) => {
    const w = waiters.current;
    waiters.current = [];
    for (const f of w) f.resolve(t);
  }, []);
  // The check failed: a send waiting for it stops, so its button reads as before again (F-17).
  const fail = useCallback((why: string) => {
    live.current.failed = true;
    setError(why);
    const w = waiters.current;
    waiters.current = [];
    for (const f of w) f.reject(new HumanCheckStopped(why));
  }, []);
  const take = useCallback(
    (t: string | undefined) => {
      live.current.token = t;
      setToken(t);
      if (t) {
        live.current.failed = false;
        flush(t);
      }
    },
    [flush],
  );
  useEffect(() => {
    let on = true;
    siteKeyOf(client).then(
      (k) => {
        if (!on) return;
        setSiteKey(k);
        const next = k ? "on" : "off";
        live.current.state = next;
        setState(next);
        if (!k) flush(undefined);
      },
      () => {
        if (!on) return;
        live.current.state = "failed";
        setState("failed");
        fail("Couldn't reach the server to start the check that you're a person.");
      },
    );
    return () => {
      on = false;
    };
  }, [client, attempt, flush, fail]);
  useEffect(() => {
    if (state !== "on" || !el.current) return;
    let on = true;
    const box = el.current;
    live.current.failed = false;
    setError(undefined);
    loadTurnstile().then(
      (t) => {
        if (!on) return;
        try {
          id.current = t.render(box, {
            sitekey: siteKey,
            action,
            appearance: "interaction-only",
            size: "flexible",
            theme,
            retry: "never",
            "refresh-expired": "auto",
            callback: (tok: string) => {
              setError(undefined);
              take(tok);
            },
            "expired-callback": () => take(undefined),
            "timeout-callback": () => {
              take(undefined);
              fail("The check that you're a person timed out.");
            },
            "error-callback": () => {
              take(undefined);
              fail("The check that you're a person didn't finish.");
              return true; // handled: Turnstile shows no error of its own
            },
          });
        } catch {
          fail("The check that you're a person didn't start.");
        }
      },
      (e: Error) => on && fail(e.message),
    );
    return () => {
      on = false;
      if (id.current) window.turnstile?.remove(id.current);
      id.current = undefined;
    };
  }, [state, siteKey, action, attempt, theme, take, fail]);
  const reset = useCallback(() => {
    take(undefined);
    if (id.current) window.turnstile?.reset(id.current);
  }, [take]);
  const ready = useCallback(async (): Promise<string | undefined> => {
    if (live.current.state === "off") return undefined;
    if (live.current.token) return live.current.token;
    // A check that already failed gives no token until Try again: stop now instead of waiting for ever.
    if (live.current.failed) throw new HumanCheckStopped("The check that you're a person didn't pass. Try again.");
    setChecking(true);
    try {
      return await new Promise<string | undefined>((resolve, reject) => waiters.current.push({ resolve, reject }));
    } finally {
      setChecking(false);
    }
  }, []);
  const retry = () => {
    take(undefined);
    live.current.failed = false;
    setError(undefined);
    if (state === "failed") {
      live.current.state = "loading";
      setState("loading");
    }
    setAttempt((n) => n + 1);
  };
  const problem = state === "failed" ? "Couldn't reach the server to start the check that you're a person." : error;
  const widget = <HumanCheckBox state={state} box={el} solved={!!token} problem={problem} onRetry={retry} />;
  const formError = (e: unknown) => (e instanceof HumanCheckStopped ? null : e);
  return { state, needed: state !== "off", token, checking, ready, widget, reset, formError };
}

/**
 * Where the widget goes (out of sight once it has passed, so no "Success!"
 * box stays behind), and what went wrong with a Try again; nothing when the
 * server doesn't use the check.
 */
function HumanCheckBox(props: {
  state: HumanCheckState;
  box: RefObject<HTMLDivElement | null>;
  solved: boolean;
  problem?: string;
  onRetry: () => void;
}) {
  if (props.state !== "on" && props.state !== "failed") return null;
  return (
    <div className={`human-check${props.solved ? " solved" : ""}`}>
      {props.state === "on" && <div ref={props.box} className="human-check-box" />}
      {props.problem && (
        <p className="error" role="alert">
          {props.problem}{" "}
          <button className="error-retry" type="button" onClick={props.onRetry}>
            Try again
          </button>
        </p>
      )}
    </div>
  );
}
