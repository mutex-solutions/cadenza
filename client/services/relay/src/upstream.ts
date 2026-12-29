import { sign, signer, type Signer } from "./jwt.ts";

/** What goes to Apple or Google: kind, id, count and server, and a title and body unless the owner chose "No names". */
export type Delivery = { token: string; kind: string; id: string; badge: number; server: string; title?: string; body?: string };
/** @internal Exported for its tests. */
export type Outcome = "sent" | "gone" | "failed";
export type Send = (d: Delivery) => Promise<Outcome>;
type Fetch = typeof fetch;

type ServiceAccount = { project_id: string; client_email: string; private_key: string; token_uri?: string };

/** Fixed wording per kind, shown unless the server sent the owner's own title and body. */
const WORDING: Record<string, { title: string; body: string }> = {
  question: { title: "An agent asks a question", body: "Open Cadenza to see it." },
  review: { title: "An agent posted work or wants your OK", body: "Open Cadenza to see it." },
  request: { title: "An agent wants to read, edit or publish something of yours", body: "Open the request to answer." },
  publish: { title: "An agent published something", body: "Open Cadenza to see it." },
  shared: { title: "Someone shared something with you", body: "Open Cadenza to see it." },
  takedown: { title: "A public page of yours was taken down", body: "Open the link to see why and to send a counter-notice." },
  device: { title: "New sign-in to your Cadenza account", body: "If this wasn't you, sign that device out in Settings." },
  summary: { title: "Notifications arrived during quiet hours", body: "Open Cadenza to see them." },
  test: { title: "Test notification from Cadenza", body: "Notifications are working." },
  key: { title: "An agent asks for a key", body: "Open the request to answer." },
};

function wording(d: Delivery): { title: string; body: string } {
  if (d.title && d.body) return { title: d.title, body: d.body };
  return (Object.hasOwn(WORDING, d.kind) ? WORDING[d.kind] : undefined) ?? { title: "Cadenza", body: "Open Cadenza to see it." };
}

/** The owner's own title and body for the tap data, so the app shows the same text when it draws the alert itself. */
function shown(d: Delivery): { title?: string; body?: string } {
  return d.title && d.body ? { title: d.title, body: d.body } : {};
}

/** The app's own Android channel (CHANNEL in the app). Unnamed, the open app shows a notification in another one. */
const ANDROID_CHANNEL = "default";

/** FCM HTTP v1, high priority so Android shows it in the background. A malformed message does not invalidate the token. */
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
    const alert = wording(d);
    const data = { kind: d.kind, id: d.id, badge: String(d.badge), server: d.server, ...shown(d) };
    const res = await doFetch(`${base}/v1/projects/${account.project_id}/messages:send`, {
      method: "POST",
      headers: { authorization: `Bearer ${await accessToken()}`, "content-type": "application/json" },
      body: JSON.stringify({
        message: {
          token: d.token,
          notification: alert,
          data,
          android: { priority: "HIGH", notification: { channel_id: ANDROID_CHANNEL } },
        },
      }),
    });
    if (res.ok) return "sent";
    if (res.status === 404) return "gone";
    if (res.status !== 400) return "failed";
    const reply = (await res.json().catch(() => null)) as {
      error?: { status?: string; details?: { errorCode?: string }[] };
    } | null;
    const error = reply?.error;
    return error?.status === "UNREGISTERED" || (Array.isArray(error?.details) && error.details.some((d) => d?.errorCode === "UNREGISTERED"))
      ? "gone"
      : "failed";
  };
}

export type APNsConfig = { key: string; keyId: string; teamId: string; topic: string; host?: string };

/**
 * APNs. The tap data sits under "body", the key expo-notifications reads into content.data.
 * 410, 400 BadDeviceToken, or 400 DeviceTokenNotForTopic (a phone that still has
 * the app under its old bundle id) is "gone".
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
    const alert = wording(d);
    const body = {
      aps: { alert, badge: d.badge, sound: "default", "mutable-content": 1 },
      body: { kind: d.kind, id: d.id, badge: d.badge, server: d.server, ...shown(d) },
    };
    const res = await doFetch(`https://${cfg.host ?? "api.push.apple.com"}/3/device/${encodeURIComponent(d.token)}`, {
      method: "POST",
      headers: { authorization: `bearer ${await bearer()}`, "apns-topic": cfg.topic, "apns-push-type": "alert", "apns-priority": "10" },
      body: JSON.stringify(body),
    });
    if (res.ok) return "sent";
    if (res.status === 410) return "gone";
    const reason = res.status === 400 ? ((await res.json().catch(() => ({}))) as { reason?: string }).reason : undefined;
    return reason === "BadDeviceToken" || reason === "DeviceTokenNotForTopic" ? "gone" : "failed";
  };
}
