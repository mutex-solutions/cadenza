// The five places of a library row, the same on every row and every width: from whom, what it is, who can see it, what
// waits, and when. The usual is a sign; only what is special gets words.
import { clockError } from "@cadenza/app-transport";
import { agentLabel, agentMark, repoName } from "../format.ts";
import { fileSize } from "../fileSize.ts";
import { accessSign, TITLE_ONLY } from "../artifact/accessSign.ts";
import { isOriginal, may, nameOf } from "../sharing/theirRow.ts";
import { NEW } from "../recent/wording.ts";
import { accessLabel, isOwn, publicSign, rowFound, rowNeed, rowVerdict, templateLabel, versionOf, type RowItem } from "./rowkind.ts";
import { shortAgo, shortSession, spokenAgo } from "./wording.ts";

/** Who can see it: a person, a person with an agent, people, anybody. It names the widest circle, with who can let themselves in. */
type SeeIcon = "me" | "agents" | "people" | "globe";
type WaitIcon = NonNullable<ReturnType<typeof rowNeed>>["icon"] | "check" | "pen" | "dot";

export interface RowFacts {
  /** The full name, always: "Claude Code", "You", "Minh Tran". */
  from: { name: string; mark: "agent" | "you" | "person" | "unknown"; agent?: string; tip: string };
  /** One short word: "Note", "Plan", "PDF", "3 files". */
  type: string;
  /** What follows the type where there is room; the first of them leaves first. */
  details: string[];
  /** Undefined from a server that doesn't say who can read it: then nothing is claimed. */
  see?: { icon: SeeIcon; words: string[]; tip: string };
  /** Said beside the title, except under Starred. */
  starred: boolean;
  /** `need`: it asks something of you. `short` leaves out what the row says above it. */
  wait?: { tone: "need" | "new" | "good" | "quiet"; icon?: WaitIcon; text: string; short: string };
  /** Where a search found its words, and what only the phone says of a drawing. */
  also: string;
  when: string;
  /** What a screen reader hears: the answers in the order they stand. */
  label: string;
}

export interface FactsOptions {
  now: number;
  /** What the new mark says (rowNewLabel). */
  newLabel?: string;
  /** Answered under Needs you. */
  done?: boolean;
  /** Changes to it that only this browser has. */
  unsaved?: boolean;
  /** The source, where there are several. */
  source?: string;
  /** Who sent the copy, from a server whose rows don't say it. */
  sender?: string;
  /** The wide list: there is room for who published it. */
  wide?: boolean;
  /** What only the phone says, of a drawing it can't change. */
  notice?: string;
  /** What the headings above the row say already, a line each: "macbook", "shop-web", "Starred". */
  said?: string;
}

const plural = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;
const lower = (s: string) => s.charAt(0).toLowerCase() + s.slice(1);
const upper = (s: string) => s.charAt(0).toUpperCase() + s.slice(1);

/** From whom, and from where. */
function fromOf(it: RowItem, o: FactsOptions): [RowFacts["from"], string[]] {
  const of = (from: Omit<RowFacts["from"], "tip">, places: (string | undefined)[] = [], session = ""): [RowFacts["from"], string[]] => {
    const known = places.filter((p) => !!p) as string[];
    return [{ ...from, tip: [`From ${from.mark === "you" ? "you" : from.name}`, ...known, session].filter(Boolean).join(" · ") }, known];
  };
  if (it.author === "shared") return of({ name: it.from ? nameOf(it.from) : o.sender || "Someone", mark: "person" });
  if (isOwn(it)) return of({ name: "You", mark: "you" }, [it.client_name]);
  const session = it.session_id && `session ${shortSession(it.session_id)}`;
  return of({ name: agentLabel(it.agent), ...agentMark(it.agent) }, [it.repo && repoName(it.repo), it.machine], session);
}

function typeOf(it: RowItem): string {
  if (it.kind === "drawing") return "Drawing";
  if (it.kind === "canvas") return "Note";
  if (it.template) return it.template_title || templateLabel(it.template);
  if (it.files) return it.files.count > 1 ? `${it.files.count} files` : it.files.ext.toUpperCase();
  return it.kind === "upload" ? "File" : "Post";
}

/** The row's access is what it would be if nobody had chosen. A server before 0.3.17 doesn't say: then the common level counts. */
export function isUsual(it: RowItem): boolean {
  const a = it.access;
  if (!a) return true;
  if (a.usual !== undefined) return a.usual;
  if (a.grants) return false;
  return isOwn(it) ? a.mode === "only_you" : a.mode === "machine" && a.machine === it.machine;
}

/** The agents that can read it, as few words: "Agents on vm0", "macbook + 2 more", "Only its agent". */
function agentWords(it: RowItem): string {
  return accessLabel(it)
    .replace(/^Agents on (.* \+ \d+ more)$/, "$1")
    .replace("Only the agent that made it", "Only its agent");
}

function seeOf(it: RowItem, o: FactsOptions): RowFacts["see"] {
  if (it.author === "shared") {
    if (!isOriginal(it)) return { icon: "people", words: ["Copy"], tip: "A copy" };
    return { icon: "people", words: [upper(may(it.role))], tip: `You ${may(it.role)} it. It is ${nameOf(it.from)}’s` };
  }
  const { open, by } = publicSign(it, o.now + clockError());
  const people = [
    it.shared_with && plural(it.shared_with, "person", "people"),
    it.invited && `${it.invited} invited`,
    it.sent && `${plural(it.sent, "copy", "copies")} sent`,
  ].filter((w) => !!w) as string[];
  const access = accessLabel(it);
  // Whoever has an open link can let themselves in. Only the tip says it: it is nobody yet.
  const links = it.links && plural(it.links, "open link", "open links");
  if (!access && !open && !people.length && !links) return undefined;
  const { icon, name = "" } = accessSign(access);
  const agents = icon === "agents" && access ? access : "";
  const readers = agents === TITLE_ONLY ? "agents see only the title" : lower(agents && name ? `${agents}, ${name}` : agents);
  const link = open ? "anyone with the link" : "";
  const tip = `Who can see it: ${["you", readers, ...people, links, link].filter(Boolean).join(", ")}`;
  if (open) {
    return { icon: "globe", words: ["Public", ...(o.wide ? [...(by ? [`by ${agentLabel(by.agent)}`] : []), ...people] : [])], tip };
  }
  if (people.length || links) return { icon: "people", words: people, tip };
  return { icon: agents ? "agents" : "me", words: isUsual(it) || !access ? [] : [agentWords(it)], tip };
}

/** What needs you first, then what is not saved, new, a draft, then your verdict. */
function waitOf(it: RowItem, name: string, o: FactsOptions): RowFacts["wait"] {
  const quiet = (text: string, short = text): RowFacts["wait"] => ({ tone: "quiet", icon: "pen", text, short });
  if (o.done) return { tone: "good", icon: "check", text: "Done", short: "Done" };
  const need = rowNeed(it);
  if (need) {
    const short = need.text.startsWith(`${name} `) ? upper(need.text.slice(name.length + 1)) : need.text;
    const more = o.unsaved ? " · not saved" : "";
    return { tone: "need", icon: need.icon, text: need.text + more, short: short + more };
  }
  if (o.unsaved) return quiet("Not saved");
  if (o.newLabel) {
    const text = o.newLabel === NEW ? "New" : "Updated";
    return { tone: "new", icon: "dot", text, short: text };
  }
  if (it.kind === "canvas" && it.canvas_version === 0) return quiet("Draft · not published", "Draft");
  const verdict = rowVerdict(it);
  if (verdict) return { tone: "good", icon: "check", text: verdict, short: verdict };
  return it.status === "changes_requested" ? quiet("Changes requested") : undefined;
}

/** What a row says, for the web and the phone alike. */
export function rowFacts(it: RowItem, o: FactsOptions): RowFacts {
  const [from, places] = fromOf(it, o);
  const type = typeOf(it);
  const see = seeOf(it, o);
  const wait = waitOf(it, from.name, o);
  const version = versionOf(it);
  const said = o.said?.split("\n") ?? [];
  const { files } = it;
  // An upload is told apart by its file, everything else by its version.
  const size = files && !it.template && it.kind !== "drawing" ? [files.count > 1 ? "" : files.meta, fileSize(files.size)] : [];
  const place = places.filter((p) => !said.includes(p));
  const starred = !!it.starred && !said.includes("Starred");
  const details = [version > 1 && `v${version}`, ...size, o.source, ...place].filter((d) => !!d) as string[];
  const label = [
    it.title || "Untitled",
    starred && "starred",
    `from ${from.mark === "you" ? "you" : from.name}`,
    ...place,
    version > 1 ? `${type} version ${version}` : type,
    see?.tip,
    wait && wait.tone !== "new" && wait.text,
    rowFound(it),
    o.source,
    spokenAgo(it.updated_at, o.now),
    o.newLabel,
  ];
  return {
    from,
    type,
    details,
    starred,
    ...(see && { see }),
    ...(wait && { wait }),
    also: [rowFound(it), o.notice].filter(Boolean).join(" · "),
    when: shortAgo(it.updated_at, o.now),
    label: label.filter(Boolean).join(", "),
  };
}
