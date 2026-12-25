/** Reporting a copy someone sent you, the same on the web and the phone. */
import { ApiError, type Client } from "@cadenza/app-transport";

const TOO_OLD = "This server is too old to take reports. Ask its admin to update it.";

/** The most characters a reason may hold, with Report and with Block and report. A server before v0.4.0 refuses or cuts one over 900 bytes. */
const MAX_REPORT_REASON = 1000;

/** What is wrong with a reason that is too long to send, or "". It counts characters as the server does: an emoji is one. */
export function reasonProblem(why: string): string {
  const length = [...why.trim()].length;
  if (length <= MAX_REPORT_REASON) return "";
  const text = (n: number) => n.toLocaleString("en-US");
  return `At most ${text(MAX_REPORT_REASON)} characters fit here, and this is ${text(length)}. Shorten it to send it.`;
}

/** The copy to report, and the version on screen when it is known: the sender can change the copy meanwhile. */
export interface CopyToReport {
  id: string;
  version?: number;
}

/** The version a link names, when it can be one: anybody can edit an address. */
export function versionIn(query: URLSearchParams): number | undefined {
  const v = query.get("version") ?? "";
  return /^[1-9]\d{0,8}$/.test(v) ? Number(v) : undefined;
}

/** Tells the server's admins about a copy sent to you. It stays, and nobody is blocked. */
export async function reportCopy(client: Client, copy: CopyToReport, why: string): Promise<void> {
  const body = { reason: why.trim(), ...(copy.version ? { version: copy.version } : {}) };
  try {
    await client.call("shared-report", { params: { id: copy.id }, body });
  } catch (e) {
    // A server from before reports has no such route; a copy taken back is a 404 with another text.
    if (e instanceof ApiError && e.message.toLowerCase().startsWith("no such api call")) throw new Error(TOO_OLD, { cause: e });
    throw e;
  }
}
