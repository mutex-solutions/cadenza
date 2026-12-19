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

/**
 * The human check for one form. While it finds out whether the server uses
 * Turnstile, and when it does, the form needs a token; the widget shows the
 * check, or what went wrong with a Try again. Each token works once: call
 * reset after sending it.
 */
export function useHumanCheck(action: string): {
  state: HumanCheckState;
  needed: boolean;
  token?: string;
  widget: ReactNode;
  reset: () => void;
} {
  const { client } = useServices();
  const [state, setState] = useState<HumanCheckState>("loading");
  const [siteKey, setSiteKey] = useState("");
  const [token, setToken] = useState<string>();
  const [error, setError] = useState<string>();
  const [attempt, setAttempt] = useState(0);
  const el = useRef<HTMLDivElement>(null);
  const id = useRef<string>(undefined);
  useEffect(() => {
    let live = true;
    siteKeyOf(client).then(
      (k) => {
        if (!live) return;
        setSiteKey(k);
        setState(k ? "on" : "off");
      },
      () => live && setState("failed"),
    );
    return () => {
      live = false;
    };
  }, [client, attempt]);
  useEffect(() => {
    if (state !== "on" || !el.current) return;
    let live = true;
    const box = el.current;
    setError(undefined);
    loadTurnstile().then(
      (t) => {
        if (!live) return;
        try {
          id.current = t.render(box, {
            sitekey: siteKey,
            action,
            callback: (tok: string) => setToken(tok),
            "expired-callback": () => setToken(undefined),
            "error-callback": () => {
              setToken(undefined);
              setError("The check that you're a person didn't finish.");
            },
          });
        } catch {
          setError("The check that you're a person didn't start.");
        }
      },
      (e: Error) => live && setError(e.message),
    );
    return () => {
      live = false;
      if (id.current) window.turnstile?.remove(id.current);
      id.current = undefined;
    };
  }, [state, siteKey, action, attempt]);
  const reset = useCallback(() => {
    setToken(undefined);
    if (id.current) window.turnstile?.reset(id.current);
  }, []);
  const retry = () => {
    setToken(undefined);
    setError(undefined);
    if (state === "failed") setState("loading");
    setAttempt((n) => n + 1);
  };
  const problem = state === "failed" ? "Couldn't reach the server to start the check that you're a person." : error;
  const widget = <HumanCheckBox state={state} box={el} problem={problem} onRetry={retry} />;
  return { state, needed: state !== "off", token, widget, reset };
}

/** Where the widget goes, and what went wrong with a Try again; nothing when the server doesn't use the check. */
function HumanCheckBox(props: { state: HumanCheckState; box: RefObject<HTMLDivElement | null>; problem?: string; onRetry: () => void }) {
  if (props.state !== "on" && props.state !== "failed") return null;
  return (
    <div className="human-check">
      {props.state === "on" && <div ref={props.box} />}
      {props.problem && (
        <p className="error" role="alert">
          {props.problem}{" "}
          <button className="linkbtn small" type="button" onClick={props.onRetry}>
            Try again
          </button>
        </p>
      )}
    </div>
  );
}
