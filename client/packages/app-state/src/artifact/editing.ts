// Several agents on one artifact, on the web and the phone: who may edit it, who made a version, and who gets what you
// write. A server before 0.3.5 sends none of it, and then the apps show none of it.
import type { AccessRequest, ArtifactAccess, Grant, PostView, Session, ThreadSummary } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { machineName, type Names } from "./access.ts";
import { ALL_AGENTS } from "./accessSign.ts";
import { onlyYou, type Who } from "./authors.ts";
import { workVersion } from "./versions.ts";

/** An agent session as an artifact names it, with the names it had then. */
export interface AgentRef {
  session_id?: string;
  agent?: string;
  machine?: string;
  /** Its session is over. */
  ended?: boolean;
}

type EditGrant = Pick<Grant, "scope" | "subject_id"> & { can_edit?: boolean };
type EditAccess = Pick<ArtifactAccess, "rule" | "machine_id" | "hidden"> & {
  grants: readonly EditGrant[];
  maker?: AgentRef;
  /** Every session that may edit, as the server works it out. */
  editors?: readonly (AgentRef & { by?: string })[];
};
type Thread = Pick<ThreadSummary, "kind" | "agent" | "machine">;

export const editWords = {
  allow: "Allow editing",
  viewOnly: "View only",
  deny: "Don't allow",
  /** Under Allow editing, and where Can edit is chosen. */
  gives: "It can add versions and read your earlier answers here.",
  /** Until that is known, editing can't be allowed. */
  checking: "Checking whether a copy of this updates automatically…",
  canEdit: "Can edit",
  canView: "Can view",
  sendTo: "Send to",
  choose: "Choose…",
} as const;

/** Whether a request is to edit, not only to read. */
export function wantsEdit(r: Pick<AccessRequest, "id"> & { wants?: string }): boolean {
  return r.wants === "edit";
}

/** "Codex on vm-03". */
export function agentOn(a: AgentRef): string {
  return a.machine ? `${agentLabel(a.agent ?? "")} on ${a.machine}` : agentLabel(a.agent ?? "");
}

/** What a permission lets do: "Can edit" or "Can view". */
export function grantRole(g: { can_edit?: boolean }): string {
  return g.can_edit ? editWords.canEdit : editWords.canView;
}

/** Whether a permission can be switched between Can edit and Can view: one session's, on work agents can add to. */
export function canSwitchEditing(g: EditGrant, artifact: { kind?: string; origin?: unknown }): boolean {
  return g.scope === "session" && g.can_edit !== undefined && artifact.kind !== "upload" && !artifact.origin;
}

/** The first row of who has access: the agent that made the artifact. */
export function makerRow(access: { maker?: AgentRef }): { who: string; what: string } | undefined {
  const { maker } = access;
  if (!maker?.agent) return undefined;
  return { who: agentOn(maker), what: maker.ended ? "made it · session ended" : "made it · can edit" };
}

/** How many sessions that edit by the setting get a row of their own. */
const SETTING_ROWS = 20;

/**
 * The sessions that edit without a permission of their own, because Settings lets agents edit each other's work: the
 * latest used first, the rest as one row.
 */
export function settingEditors(access: Pick<EditAccess, "editors">): { session_id: string; who: string; what: string }[] {
  const what = "can edit · agents edit each other's work";
  const all = choicesOf((access.editors ?? []).filter((e) => e.by === "setting"));
  const rows = all.slice(0, SETTING_ROWS).map((e) => ({ session_id: e.session_id, who: e.label, what }));
  const more = all.length - rows.length;
  return more ? [...rows, { session_id: "more", who: `${more} more ${more === 1 ? "session" : "sessions"}`, what }] : rows;
}

/**
 * What to say after Remove when that session still edits the artifact by the setting. access is as the server says it
 * after the removal.
 */
export function stillEditsLine(sessionId: string | undefined, access: Pick<EditAccess, "editors">): string | undefined {
  const e = sessionId ? (access.editors ?? []).find((x) => x.session_id === sessionId && x.by === "setting" && !x.ended) : undefined;
  if (!e) return undefined;
  return `${agentLabel(e.agent ?? "")} can still edit this: Settings lets your agents edit each other's work. Give it access as ${editWords.canView} to stop that.`;
}

/** Whether the level lets a session read: by where it runs, and who made the artifact. */
function levelOpens(level: number, access: EditAccess, session: Session, names: Names): "all" | "computer" | undefined {
  if (level >= 4) return "all";
  if (!access.maker) return undefined;
  if (level === 3) return "all";
  const from = names.sessions.find((s) => s.id === access.maker?.session_id);
  const same = from ? from.machine_id === session.machine_id : access.maker.machine === session.machine;
  return level === 2 && same ? "computer" : undefined;
}

/**
 * What to say after Remove when that session can read the artifact another way: "Codex can still read this (Agents
 * on vm-03)." access is without the permission that was removed.
 */
export function stillReadsLine(sessionId: string, access: EditAccess, level: number, names: Names): string | undefined {
  const session = names.sessions.find((s) => s.id === sessionId);
  if (!session) return undefined;
  const { machine_id } = session;
  const granted = access.grants.some((g) => g.scope === "machine" && g.subject_id === machine_id);
  const through =
    access.rule === "agents"
      ? "all"
      : granted || (access.rule === "machine" && access.machine_id === machine_id)
        ? "computer"
        : access.rule === "follow" && !access.hidden
          ? levelOpens(level, access, session, names)
          : undefined;
  if (!through) return undefined;
  const who = through === "all" ? ALL_AGENTS : `Agents on ${machineName(names, machine_id)}`;
  return `${agentLabel(session.agent)} can still read this (${who}).`;
}

/**
 * Whether a session surely can't read the artifact any more after Remove: only then may that be said. access is without
 * the permission that was removed; level is undefined when it couldn't be loaded.
 */
export function surelyOut(sessionId: string, access: EditAccess, level: number | undefined, names: Names): boolean {
  if (!names.sessions.some((s) => s.id === sessionId) || stillReadsLine(sessionId, access, level ?? 0, names)) return false;
  // From level 2 up it matters who made the artifact, and a server before 0.3.5 doesn't say.
  return access.rule !== "follow" || access.hidden || (level !== undefined && (level < 2 || !!access.maker));
}

/**
 * Who made a version: "By Codex on vm-03", "By you" or "By Mai". Nothing for a question, for your own work with one
 * version, or on a server that doesn't say. who names the people in it (writersOf).
 */
export function versionBy(
  posts: readonly (Pick<PostView, "id" | "author"> & { made_by?: AgentRef & { kind: string } })[],
  postId: string | undefined,
  thread: Thread,
  who: Who = onlyYou,
): string | undefined {
  const post = posts.find((p) => p.id === postId);
  const by = post?.made_by;
  if (!by || !workVersion(posts, postId)) return undefined;
  if (by.kind === "owner" || by.kind === "person") {
    const name = who(post);
    if (!name) return undefined;
    if (name !== "You") return `By ${name}`;
    return posts.length > 1 ? "By you" : undefined;
  }
  // A version from before names were kept is by the artifact's agent.
  return `By ${agentOn(by.agent ? by : { agent: thread.agent, machine: thread.machine })}`;
}

/** Whether a version of your canvas was made by an agent. */
export function madeByAgent(post: { made_by?: { kind: string } } | undefined): boolean {
  return post?.made_by?.kind === "agent";
}

/** Whether a person is known to have made a version. An older server doesn't say who did: then nobody is taken for it. */
export function madeByPerson(post: { made_by?: { kind: string } } | undefined): boolean {
  return !!post?.made_by && !madeByAgent(post);
}

/** Who gets an answer or a comment. */
export interface Recipient {
  /** People read it on the artifact, and no agent gets it. */
  toPeople?: boolean;
  /** "Goes to Codex on vm-03", or why it can't. */
  line: string;
  /** The session that line names: sent along, so that nobody else gets it. None when it can't. */
  session_id?: string;
  /** Whose other agents will also be able to read an attached artifact. */
  machine?: string;
  /** That agent can't get it: nothing is sent until the person picks one of the choices. */
  blocked: boolean;
  /** The sessions that can get it instead. */
  choices: { session_id: string; label: string; machine?: string }[];
}

/** Who gets something, with the one picked instead when that agent can't. */
export interface Goes {
  who?: Recipient;
  /** The session to name when it is sent. None on a server that doesn't name its agents. */
  sessionId?: string;
  /** The name of the one picked: "Codex on vm-03". */
  other?: string;
  /** Nothing is sent until one is picked. */
  blocked: boolean;
}

/** Works out who gets something from a session picked before. A pick that can't get it any more doesn't count. */
export function goesWith(who: Recipient | undefined, picked: string | null | undefined): Goes {
  const other = who?.choices.find((c) => c.session_id === picked);
  const sessionId = who?.blocked ? other?.session_id : who?.session_id;
  return {
    ...(who ? { who } : {}),
    ...(sessionId ? { sessionId } : {}),
    ...(other ? { other: other.label } : {}),
    blocked: !!who?.blocked && !other,
  };
}

function choicesOf(editors: readonly AgentRef[]): Recipient["choices"] {
  const found = editors.flatMap((e) =>
    e.session_id && !e.ended ? [{ session_id: e.session_id, label: agentOn(e), machine: e.machine }] : [],
  );
  // Two sessions of one agent on one computer: the short id tells them apart.
  return found.map((f) =>
    found.some((o) => o !== f && o.label === f.label) ? { ...f, label: `${f.label} · ${f.session_id.replace(/^s_/, "").slice(0, 4)}` } : f,
  );
}

/** Why the agent something is for can't get it, or nothing when it can. The server may know a session without its name. */
function whyNot(to: AgentRef, editors: readonly AgentRef[] | undefined): string | undefined {
  const who = to.agent ? agentOn(to) : "That agent";
  if (to.ended || editors?.some((e) => e.session_id === to.session_id && e.ended)) return `${who}'s session has ended.`;
  // Not loaded yet, or from a server that doesn't list who can edit.
  if (!editors || editors.some((e) => e.session_id === to.session_id && !e.ended)) return undefined;
  return `${who} can't edit this any more.`;
}

function pickInstead(why: string, editors: readonly AgentRef[] | undefined): Recipient {
  if (!editors) return { line: why, blocked: true, choices: [] };
  const choices = choicesOf(editors);
  const then = choices.length ? `${editWords.sendTo}:` : "No other agent can edit this, so there's no one to send it to.";
  return { line: `${why} ${then}`, blocked: true, choices };
}

/**
 * Who gets an answer (to: the question's asked_by) or a comment (to: the version's made_by). It goes to that session
 * while it can edit; otherwise the person picks another, or it stays unsent. Nothing to say on a server that doesn't
 * name it.
 */
export function recipient(to: AgentRef | undefined, access: Pick<EditAccess, "editors"> | undefined): Recipient | undefined {
  if (!to?.session_id) return undefined;
  const why = whyNot(to, access?.editors);
  if (why) return pickInstead(why, access?.editors);
  return {
    line: `Goes to ${to.agent ? agentOn(to) : "that agent"}`,
    session_id: to.session_id,
    machine: to.machine,
    blocked: false,
    choices: [],
  };
}

/** Who gets a correction: only the agent that has the first answer, so no other is offered. */
export function correctionRecipient(to: AgentRef | undefined, access: Pick<EditAccess, "editors"> | undefined): Recipient | undefined {
  const why = to?.session_id ? whyNot(to, access?.editors) : undefined;
  if (!why) return recipient(to, access);
  return { line: `${why} It can't get a new answer. Add a comment instead.`, blocked: true, choices: [] };
}

/**
 * Who gets a comment on a version: the session that made it. For a version you made, or one whose session was not kept,
 * that is the artifact's agent. reader is who shared it with you, when a person made it without an agent: then they
 * read it.
 */
export function commentRecipient(
  post: { made_by?: AgentRef & { kind: string }; attachments?: PostView["attachments"] },
  access: Pick<EditAccess, "editors" | "maker"> | undefined,
  reader?: string,
): Recipient | undefined {
  if (!post.made_by) return undefined;
  if (post.made_by.session_id) return recipient(post.made_by, access);
  if (!access) return { line: "Checking who gets this…", blocked: true, choices: [] };
  if (access.maker?.session_id) return recipient(access.maker, access);
  if (!madeByAgent(post) && post.attachments?.some((a) => a.file?.drawing)) {
    return { toPeople: true, line: "People who can open this drawing can read your comment.", blocked: false, choices: [] };
  }
  if (reader && !madeByAgent(post)) return { toPeople: true, line: `${reader} can read your comment here.`, blocked: false, choices: [] };
  const why = madeByAgent(post) ? "Can't tell which agent made this version." : "No agent made this version.";
  return access.editors && pickInstead(why, access.editors);
}
