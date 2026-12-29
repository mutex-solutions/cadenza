import type { Account, ExportStatus, ImportOutput, Me } from "@cadenza/app-transport/api";
import type { Client } from "@cadenza/app-transport";

import { fileSize } from "../fileSize.ts";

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
export function accountName(a: Pick<Account, "name" | "email" | "id"> & Partial<Pick<Account, "role">>): string {
  return a.name || a.email || (a.role === "owner" ? "Owner" : a.id);
}

/** Megabytes, rounded for a settings line: "0 MB", "0.4 MB", "12 MB". */
export function megabytes(bytes: number): string {
  const mb = bytes / (1024 * 1024);
  if (mb === 0) return "0 MB";
  if (mb < 0.05) return fileSize(bytes);
  if (mb < 10) return `${Math.round(mb * 10) / 10} MB`;
  return `${Math.round(mb)} MB`;
}

/** The first word of a name, for "Suspend Alex". */
export function firstName(name: string): string {
  return name.trim().split(/\s+/)[0] || name;
}

const n = (k: number, one: string, many: string) => `${k} ${k === 1 ? one : many}`;

/** How an export's download ended, in words: only what the server knows, not whether the file arrived or imports. */
export function exportSummary(s: Pick<ExportStatus, "state" | "files" | "missing_files">): string {
  if (s.state === "busy") return "Another export of this account is still running. Wait for it or cancel it, then export again.";
  if (s.state !== "done") return "The export stopped before it was complete. Download it again.";
  const missing = s.missing_files
    ? `${n(s.missing_files, "file is", "files are")} missing or damaged: the index.html in it lists them.`
    : "No files are missing.";
  return `The export has your artifacts and ${n(s.files, "file", "files")}. ${missing} Before you delete this account, import the export or open it, and check that what you need is there.`;
}

/** What an import added, in words. */
export function importSummary(out: ImportOutput): string {
  const added = `Added ${n(out.artifacts, "artifact", "artifacts")} and ${n(out.files, "file", "files")}`;
  const missing = out.missing_files ?? 0;
  const left = out.left_out ?? [];
  if (!missing && !left.length) return added;
  const said = [added];
  if (missing)
    said.push(
      `${n(missing, "file was", "files were")} missing or damaged in the export, so the artifacts that used ${missing === 1 ? "it" : "them"} were imported without ${missing === 1 ? "it" : "them"}`,
    );
  if (left.length) said.push(`Left out, because this server can't use them: ${left.map((l) => `${l.kind} ${l.name}`).join(", ")}`);
  return `${said.join(". ")}. Keep the original account.`;
}

/**
 * Sends an export (.zip) to the account import.
 * The server refuses it when the session now belongs to another account than `account` (another tab signed in).
 */
export function importExport(client: Pick<Client, "send">, file: Blob, account: string): Promise<ImportOutput> {
  return client.send("account-import", file, "application/zip", { account });
}
