// What a library row says about the artifact itself (the mock's "tempo" line, its thumbnail and its access line),
// from the artifact's kind and template rather than its thread state (audit RC-4, U-31 to U-34, MP-4).
import type { LibraryItem } from "@cadenza/app-transport/api";
import { agentLabel, fileSize } from "../format.ts";

/** Fields the server adds to library items for the row; all optional until every server sends them. */
interface RowExtras {
  /** Template id of the latest post: "ui-change", "options"… */
  template?: string;
  /** Uploads: how many files, the first one's extension and type, total bytes, and e.g. "12 pages". */
  files?: { count: number; ext: string; type: string; size: number; meta?: string };
  /** Canvases: the published version, 0 while unpublished. */
  canvas_version?: number;
  /** Who can read it, for your own rows. */
  access?: { mode: "only_you" | "level" | "all" | "machine" | "creator"; machine?: string; grants: number; first_grant?: string };
  /** It has a public link or a copy on a share host. */
  public?: boolean;
  /** An agent published a copy. */
  published_by?: { agent: string; at: number };
  /** A small image of an image upload. */
  thumb_url?: string;
  /** The agent asking to read it, or to publish it. */
  wants_read?: string;
  wants_publish?: string;
}

/** A library item with the row fields. */
export type RowItem = LibraryItem & RowExtras;

/** Template ids as the row names them (the mock's wording). */
const TEMPLATE_LABELS: Record<string, string> = {
  "ui-change": "Before & after",
  "test-report": "Test report",
  options: "Options",
  "perf-compare": "Before & after, in numbers",
  "data-report": "Data report",
  "design-review": "Design notes",
  plan: "Plan",
  research: "Notes",
  incident: "Incident",
  "release-notes": "Release notes",
  experiment: "Experiment",
  "bug-fix": "Bug fix",
  "code-change": "Code change",
  "feature-demo": "Feature demo",
  progress: "Progress",
};

/** @internal Exported for its tests. A template id as the row names it: "Before & after"; an unknown id reads as words. */
export function templateLabel(id: string): string {
  const known = TEMPLATE_LABELS[id];
  if (known) return known;
  const words = id.replace(/[-_]+/g, " ").trim();
  return words ? words.charAt(0).toUpperCase() + words.slice(1) : "";
}

/** The line under the title: "Before & after · round 2", "PDF · 12 pages · 2.4 MB", "Canvas · version 3". */
export function rowKind(it: RowItem): string {
  if (it.kind === "upload") {
    const f = it.files;
    if (!f) return "File";
    if (f.count > 1) return `${f.count} files · ${fileSize(f.size)}`;
    return [f.ext.toUpperCase(), f.meta, fileSize(f.size)].filter(Boolean).join(" · ");
  }
  if (it.kind === "canvas") {
    if (it.canvas_version === undefined) return "Canvas";
    return `Canvas · ${it.canvas_version > 0 ? `version ${it.canvas_version}` : "unpublished"}`;
  }
  const parts = [it.template ? templateLabel(it.template) : ""];
  if (it.posts > 1) parts.push(`round ${it.posts}`);
  if (it.status === "changes_requested") parts.push("changes requested");
  return parts.filter(Boolean).join(" · ");
}

/** What a row's thumbnail shows. */
export type RowThumb =
  { kind: "image"; url: string } | { kind: "ext"; label: string } | { kind: "bars" } | { kind: "canvas" } | { kind: "text" };

const BAR_TEMPLATES = new Set(["data-report", "perf-compare", "experiment"]);

/** The thumbnail on the right of a row. */
export function rowThumb(it: RowItem): RowThumb {
  if (it.thumb_url) return { kind: "image", url: it.thumb_url };
  if (it.kind === "upload") {
    const f = it.files;
    return { kind: "ext", label: f ? (f.count > 1 ? String(f.count) : f.ext.toUpperCase()) : "FILE" };
  }
  if (it.kind === "canvas") return { kind: "canvas" };
  return it.template && BAR_TEMPLATES.has(it.template) ? { kind: "bars" } : { kind: "text" };
}

/** Who can read your own artifact, for the row's access line: "Only you", "Agents on vm0 + 2 more". */
export function accessLabel(it: RowItem): string {
  const a = it.access;
  if (!a) return "";
  const extra = a.grants ? ` + ${a.grants} more` : "";
  if (a.mode === "all") return "All my agents";
  if (a.mode === "level") return `The level${extra}`;
  if (a.mode === "machine") return `Agents on ${a.machine ?? "a machine"}${extra}`;
  if (a.mode === "creator") return `Only the agent that made it${extra}`;
  if (!a.grants || !a.first_grant) return "Only you";
  const first = a.first_grant.charAt(0).toUpperCase() + a.first_grant.slice(1);
  return a.grants > 1 ? `${first} + ${a.grants - 1} more` : first;
}

/** What waits for you on this row, or "" (the mock's needLabel): reviews before questions, then requests. */
export function rowNeed(it: RowItem, agentInHeading: boolean): { text: string; icon: "needs" | "key" | "globe" | "users" } | null {
  const who = agentLabel(it.agent);
  if (it.status === "ready") return { text: agentInHeading ? "Wants your OK" : `${who} wants your OK`, icon: "needs" };
  if (it.open_questions > 0) return { text: agentInHeading ? "Asks a question" : `${who} asks a question`, icon: "needs" };
  if (it.wants_read) return { text: `${agentLabel(it.wants_read)} wants to read`, icon: "key" };
  if (it.wants_publish) return { text: `${agentLabel(it.wants_publish)} wants to publish`, icon: "globe" };
  if (it.needs_you)
    return { text: it.author === "shared" ? "Wants to share with you" : "Needs you", icon: it.author === "shared" ? "users" : "needs" };
  return null;
}
