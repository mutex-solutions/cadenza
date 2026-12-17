import type { Kind } from "./push.ts";
import { sign, signer, type Signer } from "./jwt.ts";

/** What goes to Apple or Google: still no text, only kind, id, count and server. */
export type Delivery = { token: string; kind: Kind; id: string; badge: number; server: string };
/** @internal Exported for its tests. */
export type Outcome = "sent" | "gone" | "failed";
export type Send = (d: Delivery) => Promise<Outcome>;
type Fetch = typeof fetch;

/** Google service account fields the relay uses. */
type ServiceAccount = { project_id: string; client_email: string; private_key: string; token_uri?: string };

/** Fixed wording per kind; it never quotes anything an agent wrote. */
const WORDING: Record<Kind, { title: string; body: string }> = {
  question: { title: "An agent asks a question", body: "Open Cadenza to see it." },
  review: { title: "An agent wants your OK", body: "Open Cadenza to see it." },
  request: { title: "An agent wants to read or publish something of yours", body: "Open the request to answer." },
  publish: { title: "An agent published something", body: "Open Cadenza to see it." },
  shared: { title: "Someone shared something with you", body: "Open Cadenza to see it." },
  device: { title: "New sign-in to your Cadenza account", body: "If this wasn't you, sign that device out in Settings." },
  summary: { title: "Notifications arrived during quiet hours", body: "Open Cadenza to see them." },
  test: { title: "Test notification from Cadenza", body: "Notifications are working." },
};

/** The notification wording for a kind, with a fixed fallback for an unknown one. */
function wording(kind: Kind): { title: string; body: string } {
  return WORDING[kind] ?? { title: "Cadenza", body: "Open Cadenza to see it." };
}

/**
 * FCM HTTP v1: a high-priority message with the fixed wording for its kind,
 * shown by Android even when the app is in the background, plus data for the
 * app to fetch the details from the server. UNREGISTERED (404) or a bad token
 * (400) is "gone".
 */
export function fcm(accountJSON: string, doFetch: Fetch, now: () => number, base = "https://fcm.googleapis.com"): Send {
  const account = JSON.parse(accountJSON) as ServiceAccount;
  let key: Promise<Signer> | undefined;
  let cached: { token: string; until: number } | undefined;
  const accessToken = async (): Promise<string> => {
    if (cached && cached.until > now()) return cached.token;
    key ??= signer("RS256", account.private_key);
    const aud = account.token_uri ?? "https://oauth2.googleapis.com/token";
    const iat = Math.floor(now() / 1000);
    const assertion = await sign(
      await key,
      {},
      {
        iss: account.client_email,
        scope: "https://www.googleapis.com/auth/firebase.messaging",
        aud,
        iat,
        exp: iat + 3600,
      },
    );
    const res = await doFetch(aud, {
      method: "POST",
      headers: { "content-type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams({ grant_type: "urn:ietf:params:oauth:grant-type:jwt-bearer", assertion }),
    });
    if (!res.ok) throw new Error(`google token: ${res.status}`);
    const out = (await res.json()) as { access_token: string; expires_in: number };
    cached = { token: out.access_token, until: now() + (out.expires_in - 60) * 1000 };
    return out.access_token;
  };
  return async (d) => {
    const alert = wording(d.kind);
    const data = { kind: d.kind, id: d.id, badge: String(d.badge), server: d.server };
    const res = await doFetch(`${base}/v1/projects/${account.project_id}/messages:send`, {
      method: "POST",
      headers: { authorization: `Bearer ${await accessToken()}`, "content-type": "application/json" },
      body: JSON.stringify({
        message: { token: d.token, notification: alert, data, android: { priority: "HIGH" } },
      }),
    });
    if (res.ok) return "sent";
    return res.status === 404 || res.status === 400 ? "gone" : "failed";
  };
}

/** APNs settings: the .p8 key, its id, the team and the app's bundle id. */
export type APNsConfig = { key: string; keyId: string; teamId: string; topic: string; host?: string };

/**
 * APNs: an alert with the fixed wording for the kind, never text from the
 * server; the tap data sits under "body", the key expo-notifications reads
 * into content.data. 410, or 400 BadDeviceToken, is "gone".
 */
export function apns(cfg: APNsConfig, doFetch: Fetch, now: () => number): Send {
  let key: Promise<Signer> | undefined;
  let cached: { jwt: string; until: number } | undefined;
  const bearer = async (): Promise<string> => {
    if (cached && cached.until > now()) return cached.jwt;
    key ??= signer("ES256", cfg.key);
    const jwt = await sign(await key, { kid: cfg.keyId }, { iss: cfg.teamId, iat: Math.floor(now() / 1000) });
    cached = { jwt, until: now() + 50 * 60 * 1000 }; // Apple accepts a token for an hour
    return jwt;
  };
  return async (d) => {
    const alert = wording(d.kind);
    const body = {
      aps: { alert, badge: d.badge, sound: "default", "mutable-content": 1 },
      body: { kind: d.kind, id: d.id, badge: d.badge, server: d.server },
    };
    const res = await doFetch(`https://${cfg.host ?? "api.push.apple.com"}/3/device/${encodeURIComponent(d.token)}`, {
      method: "POST",
      headers: { authorization: `bearer ${await bearer()}`, "apns-topic": cfg.topic, "apns-push-type": "alert", "apns-priority": "10" },
      body: JSON.stringify(body),
    });
    if (res.ok) return "sent";
    if (res.status === 410) return "gone";
    const reason = res.status === 400 ? ((await res.json().catch(() => ({}))) as { reason?: string }).reason : undefined;
    return reason === "BadDeviceToken" ? "gone" : "failed";
  };
}
