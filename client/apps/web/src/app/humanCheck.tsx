/** Cloudflare Turnstile on the public forms, only when the server asks for it (version.turnstile_site_key). */
import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import type { Client } from "@cadenza/app-transport";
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

const siteKeys = new WeakMap<Client, Promise<string>>();

/** The server's Turnstile site key ("" when it has none), asked once per client. */
function siteKeyOf(client: Client): Promise<string> {
  let p = siteKeys.get(client);
  if (!p) {
    p = client.call("version").then(
      (v) => v.turnstile_site_key ?? "",
      () => "",
    );
    siteKeys.set(client, p);
  }
  return p;
}

let loading: Promise<TurnstileApi> | undefined;

/** Turnstile's script, loaded once. */
function loadTurnstile(): Promise<TurnstileApi> {
  if (window.turnstile) return Promise.resolve(window.turnstile);
  loading ??= new Promise((resolve, reject) => {
    const s = document.createElement("script");
    s.src = SCRIPT;
    s.async = true;
    s.onload = () => (window.turnstile ? resolve(window.turnstile) : reject(new Error("Turnstile didn't load")));
    s.onerror = () => {
      loading = undefined;
      reject(new Error("The check that you're a person didn't load. Reload the page."));
    };
    document.head.appendChild(s);
  });
  return loading;
}

/**
 * The human check for one form: when the server uses Turnstile, a widget to
 * show in the form and the token it gives (undefined until it has one);
 * otherwise nothing is needed. Each token works once: call reset after
 * sending it.
 */
export function useHumanCheck(action: string): { needed: boolean; token?: string; widget: ReactNode; reset: () => void; error?: string } {
  const { client } = useServices();
  const [siteKey, setSiteKey] = useState("");
  const [token, setToken] = useState<string>();
  const [error, setError] = useState<string>();
  const el = useRef<HTMLDivElement>(null);
  const id = useRef<string>(undefined);
  useEffect(() => {
    let live = true;
    void siteKeyOf(client).then((k) => live && setSiteKey(k));
    return () => {
      live = false;
    };
  }, [client]);
  useEffect(() => {
    if (!siteKey || !el.current) return;
    let live = true;
    const box = el.current;
    loadTurnstile().then(
      (t) => {
        if (!live) return;
        id.current = t.render(box, {
          sitekey: siteKey,
          action,
          callback: (tok: string) => setToken(tok),
          "expired-callback": () => setToken(undefined),
          "error-callback": () => setToken(undefined),
        });
      },
      (e: Error) => live && setError(e.message),
    );
    return () => {
      live = false;
      if (id.current) window.turnstile?.remove(id.current);
      id.current = undefined;
    };
  }, [siteKey, action]);
  const reset = useCallback(() => {
    setToken(undefined);
    if (id.current) window.turnstile?.reset(id.current);
  }, []);
  const widget = siteKey ? <div className="human-check" ref={el} /> : null;
  return { needed: !!siteKey, token, widget, reset, error };
}
