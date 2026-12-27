/** The words of an artifact's trace: who did what and when, for its owner. The server sends ids and fixed words, never a text. */
import type { ArtifactSharing, Person, PostView, SentCopy, TraceLine } from "@cadenza/app-transport/api";
import { agentLabel } from "../format.ts";
import { versionTabs } from "../artifact/versions.ts";

/** One line: "**who**, of, what". */
export interface TraceWords {
  who: string;
  /** Whose agent it is. */
  of?: string;
  what: string;
}

export interface TraceDay {
  label: string;
  lines: TraceLine[];
}

interface Around {
  sharing: Pick<ArtifactSharing, "owner" | "copies"> & Partial<Pick<ArtifactSharing, "links">>;
  posts: readonly PostView[];
  /** Every line on screen: two people of one name are told apart. */
  lines: readonly TraceLine[];
}

const YOU = "You";
const SERVER = "The server";
const SYNC = "Keep up to date";
/** Names somebody could take to pass for one of these. */
const TAKEN = [YOU, SERVER, SYNC].map((n) => n.toLowerCase());
const ROLES: Record<string, string> = { edit: "can edit", view: "can view" };

const nameOf = (p: Person) => p.name.trim() || (p.handle ? `@${p.handle}` : "Someone");
const join = (...parts: (string | undefined)[]) => parts.filter(Boolean).join(" · ");

/** The people by their names, with the @handle where a name alone could be somebody else's. */
function namer(you: string, lines: readonly TraceLine[]): (p?: Person) => string {
  const ids = new Map<string, Set<string>>();
  for (const p of lines.flatMap((l) => [l.person, l.about])) {
    if (!p || p.id === you) continue;
    const name = nameOf(p).toLowerCase();
    ids.set(name, (ids.get(name) ?? new Set()).add(p.id));
  }
  return (p) => {
    if (!p) return "Someone";
    if (p.id === you) return YOU;
    const name = nameOf(p);
    const unsure = TAKEN.includes(name.toLowerCase()) || (ids.get(name.toLowerCase())?.size ?? 0) > 1;
    return unsure && p.handle && p.name.trim() ? `${name} (@${p.handle})` : name;
  };
}

/** What a line says after the name. */
function whatOf(l: TraceLine, n: number | undefined, about: string, copy: SentCopy | undefined, linkName?: string): string {
  const version = n ? `version ${n}` : undefined;
  const question = l.question ? `question ${l.question}` : "a question";
  const role = ROLES[l.role_to ?? ""];
  const name = copy?.name ? ` “${copy.name}”` : "";
  // An email address stays out of the trace, also here.
  const to = copy?.to && !/\S@\S/.test(copy.to) ? ` to ${copy.to}` : "";
  const page = `the public page${name}`;
  const synced = !copy ? "a public page or copy" : copy.audience === "public" ? page : `the copy${to && ` sent${to}`}`;
  const link = linkName ? `link “${linkName}”` : "a link";
  const closed = l.subject_kind === "link" || l.link_id ? "a link" : l.subject_kind === "copy" ? synced : "this artifact";
  // How it changed. A server from before it was kept, or a change this app doesn't know, leaves the plain words.
  const changed = (what: string, its: string, plain: string): string => {
    const how: Record<string, string> = {
      off: `switched off ${what}`,
      on: `switched on ${what}`,
      reset: `reset ${its}`,
      renamed: `renamed ${what}`,
      ends: `changed when ${what} ends`,
    };
    return (l.change && Object.hasOwn(how, l.change) && how[l.change]) || plain;
  };
  const copyLink = `the link of a copy${name}`;
  const told = l.about ? about : l.change === "email" ? "someone by email" : "someone";
  const words: Record<string, string> = {
    opened: "opened it",
    version: l.by_kind === "person" && n !== 1 ? join("changed the text", version) : `added ${version ?? "a version"}`,
    put_back: join("restored an earlier version", version),
    asked: join(`asked ${question}`, version),
    withdrew: `took ${question} back`,
    answered: join(`answered ${question}`, version),
    skipped: join(`skipped ${question}`, version),
    approved: `approved ${version ?? "it"}`,
    asked_changes: join("requested changes", version),
    commented: join("commented", version),
    replied: "replied to a comment",
    took_back: "took an answer or a comment back",
    dismissed: `closed ${question}`,
    ready: "marked it ready to review",
    archived: "archived it",
    reopened: "opened it again",
    renamed: "renamed it",
    unpublished: "hid it from agents",
    published: "let agents see it again",
    deleted: "deleted it",
    restored: "restored it",
    page_made: `published ${version ?? "a version"}${name && ` as${name}`}`,
    page_changed: changed(page, `the link of ${page}`, `changed the settings for ${page}`),
    page_told: `told ${told} about ${page}`,
    page_removed: `unpublished ${page}`,
    page_updated: join(`updated ${page}`, version),
    copy_sent: `sent a copy${version ? ` of ${version}` : ""}${to}`,
    copy_changed: changed(copyLink, copyLink, `changed the copy settings${name}`),
    copy_removed: `took back a copy${to && ` sent${to}`}`,
    copy_reader_removed: `removed someone from a copy${name}`,
    copy_updated: join(`updated the copy${to && ` sent${to}`}`, version),
    sync_on: `turned on ${SYNC} for ${synced}`,
    sync_off: l.by_kind === "server" ? `stopped on ${synced}` : `turned off ${SYNC} for ${synced}`,
    access_given: "gave agents access",
    access_changed: "changed which agents can read it",
    access_removed: "took access away from agents",
    mention_shared: join(l.about ? `invited ${about} by mention` : "sent an invitation by mention", role),
    mention_dropped: "mentioned someone without sharing",
    person_invited: join(l.about ? `invited ${about}` : "invited someone by email", role),
    person_joined: join(l.link_id ? `joined via ${link}` : "joined", role),
    person_removed: l.about ? `removed ${about}` : "revoked an invitation by email",
    role_changed: join(l.about ? `changed what ${about} can do` : "changed an invitation by email", role),
    person_left: "left",
    link_made: `created ${link}`,
    link_changed: changed(link, link, `changed ${link}`),
    link_deleted: "deleted a link",
    // An admin's doing after a report; without a subject it is the artifact itself.
    taken_down: `took ${closed} down after a report`,
    takedown_ended: `restored ${closed} after a takedown`,
  };
  return (Object.hasOwn(words, l.action) && words[l.action]) || "did something this app version can't show";
}

/** Says each line of a trace in words. */
export function traceWords({ sharing, posts, lines }: Around): (l: TraceLine) => TraceWords {
  const you = sharing.owner.id;
  const name = namer(you, lines);
  // The server counts a version by its post; the tabs leave out the posts that only ask.
  const numbers = new Map(versionTabs(posts).map((t, i) => [posts[i]?.seq, t.n]));
  const copies = new Map(sharing.copies.map((c) => [c.id, c]));
  const links = new Map(sharing.links?.map((l) => [l.id, l.name]));
  return (l) => {
    // A line about whom you told names the page beside the person.
    const copy = copies.get((l.subject_kind === "copy" ? l.subject_id : l.action === "page_told" ? l.link_id : "") ?? "");
    const what = whatOf(l, numbers.get(l.version), name(l.about), copy, links.get(l.link_id ?? l.subject_id ?? ""));
    if (l.by_kind === "server") return { who: ["page_updated", "copy_updated", "sync_off"].includes(l.action) ? SYNC : SERVER, what };
    const person = name(l.person);
    if (l.by_kind !== "agent") return { who: person, what };
    const yours = person === YOU;
    if (!l.agent) return { who: yours ? "Your agent" : `${person}'s agent`, what };
    // Always whose: an agent's name is its own choice.
    return { who: agentLabel(l.agent), of: yours ? "your agent" : `agent of ${person}`, what };
  };
}

const startOfDay = (ms: number) => new Date(ms).setHours(0, 0, 0, 0);

function dayName(ms: number, now: number): string {
  const d = new Date(ms);
  const days = Math.round((startOfDay(now) - startOfDay(ms)) / 86_400_000);
  const weekday = days === 0 ? "Today," : days === 1 ? "Yesterday," : d.toLocaleDateString("en-GB", { weekday: "long" });
  const year = d.getFullYear() === new Date(now).getFullYear() ? undefined : ("numeric" as const);
  return `${weekday} ${d.toLocaleDateString("en-GB", { day: "numeric", month: "long", year })}`;
}

/** The lines under their days on this device's clock, in the order they came. */
export function traceDays(lines: readonly TraceLine[], now = Date.now()): TraceDay[] {
  const days: TraceDay[] = [];
  for (const l of lines) {
    const label = dayName(l.at, now);
    const last = days.at(-1);
    if (last?.label === label) last.lines.push(l);
    else days.push({ label, lines: [l] });
  }
  return days;
}
