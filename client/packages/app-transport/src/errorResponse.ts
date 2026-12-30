// What a server's answer other than a success means: its own words, or those for what stands in front of it.
import type { ErrorBody } from "./api.gen.ts";
import { ApiError } from "./apiError.ts";

/** Turns a non-2xx response into an ApiError, using the server's error body when there is one. */
export async function errorFromResponse(res: globalThis.Response): Promise<ApiError> {
  let body: { error?: ErrorBody } | undefined;
  try {
    body = (await res.json()) as { error?: ErrorBody };
  } catch {
    body = undefined;
  }
  const e = body?.error;
  const wait = e?.retry_after || retryAfterHeader(res.headers.get("Retry-After"));
  if (e && typeof e.message === "string") {
    return new ApiError(e.kind || "error", e.message, res.status, e.fix || undefined, e.artifact_id || undefined, {
      ...e,
      retryAfter: wait,
    });
  }
  if (res.status === 429) {
    // A proxy in front of the server (Cloudflare) limits too, with its own body.
    const secs = wait ?? 60;
    return new ApiError("rate_limited", "too many attempts", 429, `try again in ${secs} s`, undefined, { retryAfter: secs });
  }
  const version = res.headers.get("Cadenza-Server-Version");
  if (res.status === 404 && version) {
    // A Cadenza server that doesn't know the /api paths predates v0.2.9: say so instead of a bare 404.
    const v = /^\d/.test(version) ? ` (v${version})` : "";
    return new ApiError("server_outdated", `this server runs an older Cadenza${v}`, 404, "update the server to use this app");
  }
  return new ApiError(res.status === 401 ? "unauthorized" : "http", `Server error (${res.status})`, res.status, undefined, undefined, {
    retryAfter: wait,
  });
}

/** Seconds from a Retry-After header given in seconds; undefined when missing or unreadable. */
function retryAfterHeader(h: string | null): number | undefined {
  if (!h || !/^\s*\d+\s*$/.test(h)) return undefined;
  return Number(h);
}
