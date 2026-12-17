import type { Account, ImportOutput, Me } from "@cadenza/app-transport/api";
import { ApiError, errorFromResponse } from "@cadenza/app-transport";

/** The line under an account's name in Settings → Accounts. */
export function roleLabel(role: string): string {
  switch (role) {
    case "owner":
      return "Owner";
    case "admin":
      return "Admin: manages accounts, sign-in and reports";
    default:
      return "Member";
  }
}

/** Whether the signed-in person runs the server: the owner or an admin. */
export function isAdmin(me: Pick<Me, "role"> | null | undefined): boolean {
  return me?.role === "owner" || me?.role === "admin";
}

/** What an admin may do to one account; nothing to the owner or to yourself. */
export interface AccountActions {
  /** The role button: "admin" (Make admin), "member" (Make member) or null. */
  setRole: "admin" | "member" | null;
  /** Suspend or lift a suspension. */
  suspend: boolean;
}

/** The buttons an account's row shows to me. Only the owner changes an admin. */
export function accountActions(me: Pick<Me, "owner_id" | "role">, a: Pick<Account, "id" | "role">): AccountActions {
  const none = { setRole: null, suspend: false };
  if (a.role === "owner" || a.id === me.owner_id || !isAdmin(me)) return none;
  if (a.role === "admin" && me.role !== "owner") return none;
  return { setRole: a.role === "admin" ? "member" : "admin", suspend: true };
}

/** The name an account goes by: its name, else its email. */
export function accountName(a: Pick<Account, "name" | "email" | "id">): string {
  return a.name || a.email || a.id;
}

/** Megabytes, rounded for a settings line: "0 MB", "0.4 MB", "12 MB". */
export function megabytes(bytes: number): string {
  const mb = bytes / (1024 * 1024);
  if (mb === 0) return "0 MB";
  if (mb < 10) return `${Math.round(mb * 10) / 10} MB`;
  return `${Math.round(mb)} MB`;
}

/** The first word of a name, for "Suspend Alex". */
export function firstName(name: string): string {
  return name.trim().split(/\s+/)[0] || name;
}

/** What an import added, in words. */
export function importSummary(out: ImportOutput): string {
  const n = (k: number, one: string, many: string) => `${k} ${k === 1 ? one : many}`;
  return `Added ${n(out.artifacts, "artifact", "artifacts")} and ${n(out.files, "file", "files")}`;
}

/**
 * Sends an export (.zip) to the account import, which takes the raw file as
 * its body rather than JSON.
 */
export async function importExport(file: Blob, opts: { baseUrl?: string; fetch?: typeof fetch } = {}): Promise<ImportOutput> {
  const doFetch = opts.fetch ?? ((input: RequestInfo | URL, init?: RequestInit) => globalThis.fetch(input, init));
  let res: Response;
  try {
    res = await doFetch(`${opts.baseUrl ?? ""}/v1/account/import`, {
      method: "POST",
      headers: { "Content-Type": "application/zip", Accept: "application/json" },
      body: file,
      credentials: "same-origin",
    });
  } catch {
    throw new ApiError("offline", "Can't reach the Cadenza server. Check your connection.", 0);
  }
  if (!res.ok) throw await errorFromResponse(res);
  return (await res.json()) as ImportOutput;
}
