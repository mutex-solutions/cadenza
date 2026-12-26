import { fileSize } from "../format.ts";
import { templateLabel } from "../library/rowkind.ts";
import type { ThreadSummary } from "@cadenza/app-transport/api";
import { agentLabel, repoName, timeAgo } from "../format.ts";

/** Kinds of artifacts the owner makes; everything else an agent made. */
const OWNER_KINDS = ["canvas", "upload"] as const;

/** Anything with an artifact kind; agents' threads may have none. */
export interface Kinded {
  kind?: string;
}

/** True for your own uploads and canvases. */
export function isOwnArtifact(t: Kinded): boolean {
  return (OWNER_KINDS as readonly string[]).includes(t.kind ?? "");
}

/** One step of the path header: `vm0 › Claude Code › title`. */
export interface Crumb {
  label: string;
  /** The current artifact: shown, not a link. */
  current?: boolean;
  /** The agent session this step names: pressing it shows only that session. */
  session?: string;
  /** The source this step names ("home" for this server): pressing it shows only that source. */
  source?: string;
}

/** The session an agent's artifact came from, when the library knows it. */
export interface CrumbSession {
  id: string;
  repo?: string;
}

/**
 * Where an artifact sits, for the header: "Yours › title" or `vm0 › shop-web › title`, after its source's name when
 * there are several sources.
 */
export function artifactCrumbs(
  t: Kinded & Pick<ThreadSummary, "machine" | "agent" | "title">,
  session?: CrumbSession,
  source?: { id: string; name: string },
): Crumb[] {
  const from = source ? [{ label: source.name, source: source.id }] : [];
  const title = { label: t.title, current: true };
  if (isOwnArtifact(t)) return [...from, { label: "Yours" }, title];
  const machine = t.machine ? [{ label: t.machine }] : [];
  const repo = session?.repo ? { label: repoName(session.repo), session: session.id } : { label: agentLabel(t.agent) };
  return [...from, ...machine, repo, title];
}

/** A time as a phrase: "just now", "4 min ago", or a date when it's over a week. */
export function agoText(ms: number, now: number = Date.now()): string {
  const t = timeAgo(ms, now);
  return t === "now" ? "just now" : /^\d{4}-/.test(t) ? t : `${t} ago`;
}

/** "version 1 of 3" for a version that is not the newest; nothing for the newest. */
export function olderPlace(shown: number, newest: number): string {
  return shown < newest ? `version ${shown} of ${newest}` : "";
}

/**
 * The small line under the title: "Canvas · edited 5 min ago". The tabs name the newest version; on an older one,
 * `shown`, the line says where it stands: "Canvas · version 1 of 3 · edited 2 h ago".
 */
export function artifactMeta(
  t: Kinded & Pick<ThreadSummary, "updated_at" | "posts"> & { template?: string; files?: { count: number; ext: string; size: number } },
  now: number = Date.now(),
  shown: number = t.posts,
): string {
  const when = agoText(t.updated_at, now);
  const version = olderPlace(shown, t.posts);
  const line = (...parts: string[]) => parts.filter(Boolean).join(" · ");
  if (t.kind === "canvas") return line("Canvas", version, `edited ${when}`);
  if (t.kind === "upload") {
    const f = t.files;
    if (!f) return line("Upload", version, when);
    const what = f.count > 1 ? `${f.count} files` : f.ext.toUpperCase();
    return line(what, fileSize(f.size), version, `uploaded ${when}`);
  }
  return line(t.template ? templateLabel(t.template) : "", version, when);
}
