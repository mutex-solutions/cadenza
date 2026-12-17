/**
 * Settings read when the app starts, from /config.js (ADR-0020): one web
 * build runs inside the server or in the cadenza-web image, which answers
 * /config.js with the API's address (CADENZA_API_URL) when it starts.
 */
export interface RuntimeConfig {
  /** The API's address, e.g. "https://cadenza-api.example.com"; empty means this origin. */
  apiUrl?: string;
}

declare global {
  interface Window {
    cadenzaConfig?: RuntimeConfig;
  }
}

/** The API address from /config.js, without a trailing slash; "" for the same origin. */
export function apiUrl(config: RuntimeConfig | undefined = globalThis.window?.cadenzaConfig): string {
  const url = config?.apiUrl;
  return typeof url === "string" ? url.trim().replace(/\/+$/, "") : "";
}
