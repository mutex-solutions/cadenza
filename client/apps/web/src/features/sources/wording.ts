/** What a source's band and its row in the sidebar say. */
import { timeAgo } from "@cadenza/app-state";
import type { SourceStatus } from "./sourceModel.ts";

/** What a band or row needs to say how a source is doing. */
export interface SourceLine {
  host: string;
  mode?: string;
  status: SourceStatus;
  needs: number;
  total: number;
  lastOk?: number;
}

/** modeName is how a band names a server's mode: "Local", "Public". */
export function modeName(mode: string | undefined): string {
  if (!mode) return "";
  return mode.charAt(0).toUpperCase() + mode.slice(1);
}

function needLine(needs: number, total: number): string {
  if (!total) return "nothing yet";
  return needs ? `${needs} ${needs === 1 ? "needs" : "need"} you` : "";
}

/**
 * bandLine is the line after a source's name: "cadenza.acme.dev · Public · 2 need you",
 * "… · Signed out", or "… · can't reach it · last updated 2 h ago".
 */
export function bandLine(s: SourceLine, now: number): string {
  if (s.status === "signed-out") return `${s.host} · Signed out`;
  if (s.status === "offline")
    return `${s.host} · can't reach it${s.lastOk ? ` · last updated ${timeAgo(s.lastOk, now).replace(/^now$/, "a moment")} ago` : ""}`;
  const parts = [s.host, modeName(s.mode)];
  if (s.status === "ok") parts.push(needLine(s.needs, s.total));
  return parts.filter(Boolean).join(" · ");
}

/** statusWord is the sidebar row's short status. */
export function statusWord(status: SourceStatus): string {
  return { "signed-out": "Signed out", loading: "Connecting…", ok: "", offline: "Can't reach it" }[status];
}
