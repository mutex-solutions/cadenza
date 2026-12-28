// The Cadenza push relay as a Cloudflare Worker. Self-hosted servers reach the official apps through it: it
// checks each server's signature, applies limits and forwards a kind, an id and a count to Apple or Google, and
// a title and body unless the owner chose to show nothing personal.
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
  SERVER_LIMIT: Limiter;
  HANDLE_LIMIT: Limiter;
};

export async function depsFrom(env: Env, doFetch: typeof fetch = fetch, now: () => number = Date.now): Promise<Deps> {
  const send: Deps["send"] = {};
  if (env.FCM_SERVICE_ACCOUNT) send.fcm = fcm(env.FCM_SERVICE_ACCOUNT, doFetch, now);
  if (env.APNS_KEY && env.APNS_KEY_ID && env.APNS_TEAM_ID && env.APNS_TOPIC) {
    const cfg = { key: env.APNS_KEY, keyId: env.APNS_KEY_ID, teamId: env.APNS_TEAM_ID, topic: env.APNS_TOPIC };
    send.apns = apns(env.APNS_HOST ? { ...cfg, host: env.APNS_HOST } : cfg, doFetch, now) satisfies Send;
  }
  return {
    key: await handleKey(env.HANDLE_KEY),
    send,
    pushLimit: env.PUSH_LIMIT,
    serverLimit: env.SERVER_LIMIT,
    handleLimit: env.HANDLE_LIMIT,
    now,
  };
}

let deps: Promise<Deps> | undefined;

export default {
  async fetch(req: Request, env: Env): Promise<Response> {
    deps ??= depsFrom(env);
    return handle(req, await deps);
  },
};
