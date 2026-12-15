// The Cadenza push relay as a Cloudflare Worker (ADR-0016). Self-hosted
// servers reach the official iOS and Android apps through it without it
// ever seeing content: it checks each server's signature, applies limits
// and forwards a kind, an id and a count to Apple or Google.
import { handleKey } from "./handles.ts";
import { handle, type Deps, type Limiter } from "./relay.ts";
import { apns, fcm, type Send } from "./upstream.ts";

/** The Worker's bindings and secrets (wrangler.toml, `wrangler secret put`). */
export type Env = {
  HANDLE_KEY: string; // secret: 32 bytes, base64url
  FCM_SERVICE_ACCOUNT?: string; // secret: the Firebase service account JSON
  APNS_KEY?: string; // secret: the .p8 key
  APNS_KEY_ID?: string;
  APNS_TEAM_ID?: string;
  APNS_TOPIC?: string; // the iOS app's bundle id
  APNS_HOST?: string; // api.sandbox.push.apple.com for development builds
  PUSH_LIMIT: Limiter;
  HANDLE_LIMIT: Limiter;
};

/** Builds the relay's dependencies from the environment. */
export async function depsFrom(env: Env, doFetch: typeof fetch = fetch, now: () => number = Date.now): Promise<Deps> {
  const send: Deps["send"] = {};
  if (env.FCM_SERVICE_ACCOUNT) send.fcm = fcm(env.FCM_SERVICE_ACCOUNT, doFetch, now);
  if (env.APNS_KEY && env.APNS_KEY_ID && env.APNS_TEAM_ID && env.APNS_TOPIC) {
    const cfg = { key: env.APNS_KEY, keyId: env.APNS_KEY_ID, teamId: env.APNS_TEAM_ID, topic: env.APNS_TOPIC };
    send.apns = apns(env.APNS_HOST ? { ...cfg, host: env.APNS_HOST } : cfg, doFetch, now) satisfies Send;
  }
  return { key: await handleKey(env.HANDLE_KEY), send, pushLimit: env.PUSH_LIMIT, handleLimit: env.HANDLE_LIMIT, now };
}

let deps: Promise<Deps> | undefined;

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    deps ??= depsFrom(env);
    return handle(req, await deps);
  },
};
