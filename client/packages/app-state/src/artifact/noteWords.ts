// What a note that saves itself says, on the web and the phone: how far saving is, who can read it, and what happened
// when two wrote at once.
import { serverNow } from "@cadenza/app-transport";
import type { ArtifactAccess, MadeBy } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { ALL_AGENTS, NO_AGENT, ONLY_YOU, unreadWords } from "./accessSign.ts";
import { isAnothers } from "./authors.ts";
import { agentOn } from "./editing.ts";

export const noteStatusWords = {
  saved: "Saved",
  saving: "Saving…",
  onPhone: "Saved on this phone",
  inBrowser: "Saved in this browser",
  failed: "Not saved. Try again",
  /** The text itself has to change first: trying again can't help. */
  tooLong: "Not saved",
} as const;

export const noteWords = {
  everything: "Your agents can read notes while you write them.",
  makeOnlyYou: "Make new notes Only you",
  newNotes: "New notes",
  onlyYou: ONLY_YOU,
  seeTitle: unreadWords(true),
  onlyYouHint: "Agents don't know a new note exists until you allow it.",
  seeTitleHint: "At the access level Everything, agents can read it too.",
  useOld: "Use this text",
  discardOld: "Discard",
  show: "Show",
} as const;

/** The strip after a merge in which lines of both were changed. */
export interface NoteStrip {
  text: string;
  /** "Show version 8", when a version holds the other text. */
  action?: string;
  version?: number;
}

const KEPT = " Yours were kept.";

/**
 * by is who made the other text: an agent, another person in the note (who, from writersOf), or the same person
 * somewhere else. version holds it; 0 when none does.
 */
export function mergeStrip(by: MadeBy | undefined, version: number, who = "You"): NoteStrip {
  const where = version ? { action: `Show version ${version}`, version } : {};
  if (by?.kind !== "agent" && !isAnothers(who)) return { text: "Also changed on another device.", ...where };
  const writer = by?.kind !== "agent" ? who : by.agent ? agentOn(by) : "An agent";
  return { text: `${writer} changed lines you were writing.${KEPT}`, ...where };
}

/** The same when nothing of yours was kept: what you took out is back. */
export const backStrip = (strip?: NoteStrip): NoteStrip | undefined => strip && { ...strip, text: strip.text.replace(KEPT, "") };

/** The same for everybody but who wrote the lines that stayed: other and by say whose are in `version`, unless they are yours. */
export function replacedStrip(who: string, version: number, by?: MadeBy, other = "You"): NoteStrip {
  const agent = by?.agent ? agentOn(by) : "an agent";
  const whose = !by ? "you were" : `${by.kind === "agent" ? agent : other} was`;
  return { text: `${who} changed lines ${whose} writing.`, action: `Show version ${version}`, version };
}

/** "v7 · you", "v8 · Codex on vm-03", "v9 · Mai". who names the people (writersOf). */
export function versionLine(version: number, by?: MadeBy, who = "You"): string {
  const person = isAnothers(who) ? who : "you";
  const writer = by?.kind === "agent" ? (by.agent ? agentOn(by) : "an agent") : person;
  return `v${version} · ${writer}`;
}

/** The strip over a note whose earlier draft agents have not seen. */
export function oldDraftLine(updatedAt: number, now = Date.now()): string {
  const day = new Date(updatedAt);
  const sameYear = day.getFullYear() === new Date(now).getFullYear();
  const date = day.toLocaleDateString("en-GB", { day: "numeric", month: "short", ...(sameYear ? {} : { year: "numeric" }) });
  return `Changes from ${date} that agents haven't seen.`;
}

type Access = Pick<ArtifactAccess, "rule" | "hidden" | "readers" | "all_agents" | "unpublished"> & {
  grants?: readonly unknown[];
  editors?: readonly { agent?: string; machine?: string; ended?: boolean }[];
};

/**
 * The line of a new note before its first version: what will be true of it. onlyYou is how it starts, and at the level
 * Everything agents read what follows the level.
 */
export function newNoteLine(onlyYou: boolean, level = 0): string {
  if (onlyYou) return noteWords.onlyYou;
  return level >= 4 ? ALL_AGENTS : "Agents will see the title";
}

/** The line under a note's title: who can read it, the widest first. */
export function accessLine(access: Access | undefined, o: { publicLink?: boolean } = {}): string {
  if (o.publicLink) return "Published";
  if (!access) return noteWords.onlyYou;
  if (access.unpublished) return NO_AGENT;
  const editors = [...new Set((access.editors ?? []).flatMap((e) => (e.agent && !e.ended ? [agentLabel(e.agent)] : [])))];
  if (editors.length) return `${editors[0]}${editors.length > 1 ? ` and ${editors.length - 1} more` : ""} can edit`;
  // Readers counts recent sessions, not everyone allowed by the rule. Older servers omit all_agents.
  const followsAll = access.rule === "follow" && !access.hidden && access.readers > 0 && !access.grants?.length;
  if (access.all_agents || access.rule === "agents" || followsAll) return ALL_AGENTS;
  if (access.rule === "machine" || access.grants?.length || access.readers > 0) return "Some agents can read this";
  return unreadWords(!access.hidden);
}

/**
 * "Published · updates 10 min after the last change" while a copy waits, "Published · up to date" once the server
 * says it is. A copy can also be behind with no wait left: its turn hasn't come, or its source is away.
 */
export function copyWaitLine(
  copy: { waits_until?: number; behind?: number; state?: string },
  now = serverNow(),
): { text: string; updateNow: boolean } {
  // Nobody knows whether this one arrived, and it can't be updated: it is published again or unpublished under Share.
  if (copy.state === "unconfirmed") return { text: "Published · not confirmed", updateNow: false };
  if (copy.waits_until && copy.waits_until > now) return { text: "Published · updates 10 min after the last change", updateNow: true };
  // The deadline passed on this screen, and the server hasn't said yet what came of it.
  if (copy.behind || copy.waits_until) return { text: "Published · not up to date yet", updateNow: true };
  return { text: "Published · up to date", updateNow: false };
}
