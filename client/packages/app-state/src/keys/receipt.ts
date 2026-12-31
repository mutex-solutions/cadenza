/**
 * How a request stands, for both apps: a row of a list, a card in use, a receipt. How it stands is the server's word and
 * always shows. What it was about shows only once this device checked it (known.ts); nothing here guesses.
 */
import type { KeyRequestRow, KeyRun } from "@cadenza/app-transport/keysApi";
import type { KnownRow } from "./known.ts";
import type { Duration, SignedRequest } from "./parts.ts";
import { agentOf, asksText, commandOf, siteText, thingsText, titleOf, usedText, type KeyTitle } from "./plan.ts";
import { counted, endText, FULL, leftText, spentText } from "./times.ts";

/**
 * waiting: for the person. sent: given, nothing started yet. live: more uses may start. running: its one command runs.
 * still: no new uses, but a command runs. stopped, over: a permission for a time that ended. worked, failed: the one use
 * and how it ended. unknown: maybe used. unused: given, and nothing ran or was filled. filled, partly: a page. refused,
 * expired, ended: never given. self: a passkey, which the person used themselves.
 */
type KeyStage =
  | "waiting"
  | "sent"
  | "live"
  | "running"
  | "still"
  | "stopped"
  | "over"
  | "worked"
  | "failed"
  | "unknown"
  | "unused"
  | "filled"
  | "partly"
  | "refused"
  | "expired"
  | "ended"
  | "self";

/** What the server says once the person signed in themselves. */
const DONE = "done";

const isRunning = (run: KeyRun) => run.launched && run.result === "running";
/** Authorized, and nobody said whether it started. */
const isUnresolved = (run: KeyRun) => !run.launched && !["worked", "failed", "did_not_run"].includes(run.result);

/** Confirmed uses, uses nobody knows about, and starts that did nothing. The list has only the first hundred starts. */
function tally(row: KeyRequestRow): { yes: number; maybe: number; no: number; hidden: number } {
  const no = row.runs.filter((run) => run.result === "did_not_run").length;
  const maybe = row.runs.filter(isUnresolved).length;
  const yes = row.runs.length - no - maybe;
  const all = { yes: Math.max(yes, row.confirmed), maybe: Math.max(maybe, row.unknown), no: Math.max(no, row.did_not_run) };
  return { ...all, hidden: Math.max(0, row.confirmed + row.unknown + row.did_not_run - row.runs.length) };
}

/** @internal Exported for its test. */
export function usageText(row: KeyRequestRow): string {
  const { yes, maybe } = tally(row);
  if (!yes) return maybe ? "May have been used" : "Not used";
  return `Used ${maybe ? "at least " : ""}${yes === 1 ? "once" : `${yes} times`}`;
}

const endOf = (row: KeyRequestRow) => row.until || row.given + row.duration;
/** Only a server update ends a permission. The reader's clock estimates the countdown. */
const open = (row: KeyRequestRow) => !!row.given && (row.state === "sent" || row.state === "live");
/** Never more than the person chose, however far behind the reader's clock is. */
const secondsLeft = (row: KeyRequestRow, now: number): number =>
  row.duration && open(row) ? Math.max(0, Math.min(row.duration, endOf(row) - now)) : 0;

/** A single command can also be stopped after consuming its permission. @internal Exported for its test. */
export const canStop = (row: KeyRequestRow): boolean => open(row) || (row.result === "consumed" && row.runs.some(isRunning));

const ranOut = (row: KeyRequestRow) => ["over", "expired"].includes(row.result);

/** How a permission for a time ended. Stopped is only what somebody stopped, not what the computer ended. */
const overWord = (row: KeyRequestRow) => (ranOut(row) ? "Time over" : row.result === "stopped" ? "Stopped" : "Ended");

function stageOf(row: KeyRequestRow, fill: boolean): KeyStage {
  if (row.state === "waiting") return "waiting";
  if (row.result === DONE) return "self";
  if (!row.given) return row.result === "refused" || row.result === "expired" ? row.result : "ended";
  if (open(row)) return row.duration ? "live" : "sent";
  const runs = row.runs.some(isRunning);
  if (row.duration) return runs ? "still" : ranOut(row) ? "over" : "stopped";
  if (runs) return "running";
  const { yes, maybe } = tally(row);
  const result = row.runs.at(-1)?.result;
  if (yes) return fill ? (result === "failed" ? "partly" : "filled") : result === "failed" ? "failed" : "worked";
  if (maybe) return "unknown";
  return "unused";
}

const IN_USE: readonly KeyStage[] = ["live", "still", "running", "sent"];
const isInUse = (row: KeyRequestRow): boolean => IN_USE.includes(stageOf(row, false));

const isFill = (request: SignedRequest | undefined) => request?.method === "fill";
const SECONDS_TO_REPORT = 90;

/** Whether the form went to the site, where the agent asked for that too. The page may have sent it by itself, unseen. */
function pressText({ submitted }: KeyRun, request: SignedRequest | undefined): string {
  if (!request?.submit) return "";
  return submitted ? " · Submitted" : " · Not known if submitted";
}

/** How the computer ended a command, where the command didn't end by itself. */
const ENDS: Record<string, string> = {
  stopped: "Stopped",
  expired: "Ended with its time",
  lost: "Ended with the agent or Cadenza on the computer",
  unheard: "Ended: Cadenza couldn’t check with the server",
};

/** What became of one start. */
function runText(run: KeyRun, now: number, request: SignedRequest | undefined): string {
  const fill = isFill(request);
  if (run.result === "did_not_run") return fill ? "Not filled" : "Did not run";
  if (run.result === "worked") return fill ? `Filled${pressText(run, request)}` : "Worked";
  if (run.result === "failed") return fill ? "Partly filled" : (ENDS[run.reason] ?? `Failed, code ${run.code}`);
  if (isRunning(run)) return "Running";
  return isUnresolved(run) && now - run.at < SECONDS_TO_REPORT ? "Waiting" : "Result unknown";
}

/** What there is to know of a page that was filled or wasn't. A page can say anything, so nothing of its own words is here. */
const FILL_REASONS: Record<string, string> = {
  wrong_site: "The page had another address.",
  browser_kept: "This browser keeps what is filled in.",
  page_changed: "The page changed at that moment.",
  field_missing: "The page had no such field.",
  field_ambiguous: "More than one field on the page would fit.",
  field_blocked: "A field on the page couldn’t be filled.",
  fill_failed: "The page didn’t take what was filled in.",
  expired: "Its time was over.",
  stopped: "It was stopped.",
  lost: "Cadenza on the computer ended.",
};

/** A line in three pieces, so that the computer's name can open its page. */
export interface KeyLine {
  before: string;
  computer?: string;
  after?: string;
}

export interface KeyLog {
  usage: string;
  /** what: missing where the command was not kept. bad: it failed or didn't run. */
  items: { what?: string; about: string; bad: boolean }[];
  /** How many starts followed the ones in the list. */
  hidden: number;
}

/** What the person should know after a use. one, many: a program may have kept it, or them. page: the agent may be signed in. */
type KeptNote = "one" | "many" | "page";

export interface KeyFace {
  stage: KeyStage;
  above: KeyLine;
  title: KeyTitle;
  below?: string;
  /** Who a page was filled for and when, where the line above only leads to its address. */
  by?: KeyLine;
  /** Time left, or what still runs; share: of its time, from 0 to 1. */
  clock?: { big: string; small: string; share?: number };
  stop: boolean;
  /** What the label over the command says, where it was for one. */
  command?: string;
  /** Why a page was not filled, or that its browser kept it. */
  reason?: string;
  log?: KeyLog;
  why?: string;
  kept?: KeptNote;
}

/** Without a report nobody knows; with any use, or a use nobody knows about, something may have been kept. */
function keptNote(row: KeyRequestRow, request: SignedRequest | undefined, stage: KeyStage): KeptNote | undefined {
  const { yes, maybe } = tally(row);
  if (stage === "self") return "page";
  if (!yes && !maybe) return undefined;
  if (stage === "filled" || (isFill(request) && row.duration && yes)) return "page";
  return (request?.fields.length ?? 1) > 1 ? "many" : "one";
}

const NOT_GIVEN: readonly KeyStage[] = ["refused", "expired", "ended"];

/** What stands over the address of a page once the request is over. */
const PAGE_LINES: Partial<Record<KeyStage, string>> = {
  filled: "Filled at",
  partly: "Partly filled at",
  unknown: "May have been used at",
  unused: "Not filled at",
  // Only what the person said: nobody knows whether they are.
  self: "You said you signed in at",
};

/** The recorded closing time can differ from the scheduled end. */
function endedAt(row: KeyRequestRow, now: number): string {
  return endText(row.closed || endOf(row), now);
}

function historyEnd(row: KeyRequestRow, now: number): string {
  return `${row.closed ? "until" : "scheduled until"} ${endedAt(row, now)}`;
}

function lineOf(stage: KeyStage, row: KeyRequestRow, request: SignedRequest, now: number): [before: string, after: string] {
  const by = `${agentOf(request)} on `;
  const given = endText(row.given || row.asked, now);
  const closed = row.closed ? endText(row.closed, now) : "";
  const at = request.method === "fill" ? ", at" : "";
  switch (stage) {
    case "waiting":
      return [by, ` ${asksText(request)}`];
    case "sent":
      return [`Given to ${by}`, `, ${given}${at}`];
    case "live":
    case "still":
      return [`In use by ${by}`, ""];
    case "running":
      return [`In use by ${by}`, `, since ${given}`];
    case "stopped":
    case "over":
      return [`${overWord(row)} for ${by}`, ""];
    case "worked":
    case "failed":
      return [`${usageText(row)} by ${by}`, `, ${given}`];
    case "unknown":
      return [`May have been used by ${by}`, `, ${given}`];
    case "refused":
      return [`Refused for ${by}`, closed ? `, ${closed}` : ""];
    case "expired":
      return [`Request from ${by}`, closed ? ` ran out ${closed}` : " ran out"];
    case "ended":
      return [`Request from ${by}`, closed ? ` ended ${closed}` : " ended"];
    // What became of a page stands in PAGE_LINES.
    default:
      return [`Not used by ${by}`, `, ${given}`];
  }
}

function logOf(row: KeyRequestRow, request: SignedRequest, now: number): KeyLog {
  const fill = isFill(request);
  const items = [...row.runs]
    .sort((a, b) => b.attempt - a.attempt)
    .map((run) => {
      const about = runText(run, now, request);
      const reason = fill && FILL_REASONS[run.reason] ? ` · ${FILL_REASONS[run.reason]}` : "";
      return {
        what: fill ? "Fill in" : run.argv.length ? usedText(run.argv, run.program) : undefined,
        about: `${endText(run.at, now)} · ${about}${reason}${run.cut ? " · Only its start is shown" : ""}`,
        bad: run.result === "failed" || run.result === "did_not_run",
      };
    });
  return { usage: usageText(row), items, hidden: tally(row).hidden };
}

/** What the label over a command says of it. */
function commandLabel(stage: KeyStage, row: KeyRequestRow, asked: Duration, now: number): string {
  if (stage === "waiting") return asked ? "Planned command" : "Once, for this command";
  if (NOT_GIVEN.includes(stage)) return asked ? "Planned command · Nothing ran" : "Did not run";
  if (stage === "sent") return "Not started yet";
  if (stage === "unused") return "Did not run";
  const run = row.runs.at(-1);
  return run ? runText(run, now, undefined) : "Result unknown";
}

function clockOf(stage: KeyStage, row: KeyRequestRow, fill: boolean, now: number): KeyFace["clock"] {
  if (stage === "live") {
    const left = secondsLeft(row, now);
    const what = fill ? "for this page" : "for any command";
    return {
      big: leftText(left),
      small: `${what}, until ${endText(endOf(row), now)}`,
      share: left ? Math.min(1, left / row.duration) : undefined,
    };
  }
  if (stage === "running") return { big: "Running", small: "no new uses" };
  if (stage !== "still") return undefined;
  return {
    big: `${counted(row.runs.filter(isRunning).length, "command")} still running`,
    small: `${overWord(row)} ${endedAt(row, now)}, no new uses`,
  };
}

/** What stands under the site or name: what was given and for how long, or what was asked for. */
function belowOf(stage: KeyStage, row: KeyRequestRow, request: SignedRequest, now: number): string | undefined {
  const fill = isFill(request);
  const things = thingsText(request.fields);
  const scope = fill ? "This page" : "Any command";
  const last: KeyRun | undefined = row.runs.at(-1);
  if (stage === "live" || stage === "still") return undefined;
  if (stage === "stopped") {
    // Without its closing nobody knows how long it had: only its start and its scheduled end.
    if (!row.closed) return `${scope}, ${endText(row.given, now)} ${historyEnd(row, now)}`;
    return `${scope}, ${historyEnd(row, now)} (${spentText(row.closed - row.given, row.duration as Duration)})`;
  }
  if (stage === "over") return `${scope}, ${historyEnd(row, now)}`;
  if (stage === "self") return `${things} · Nothing was filled`;
  if (fill && stage === "unused") return undefined;
  if (stage === "filled") return `${things}${last ? pressText(last, request) : ""}`;
  if (NOT_GIVEN.includes(stage)) {
    if (fill) return "Nothing was filled";
    if (request.duration) return `Asked for any command, for ${FULL[request.duration]}`;
  }
  return fill || request.fields.length > 1 ? things : undefined;
}

/** A request this device checked, once it waits no more. */
export function faceOf({ row, computer }: KnownRow, request: SignedRequest, now: number): KeyFace {
  const fill = isFill(request);
  const stage = stageOf(row, fill);
  const page = fill ? PAGE_LINES[stage] : undefined;
  const [before, after] = lineOf(stage, row, request, now);
  const last: KeyRun | undefined = row.runs.at(-1);
  const notGiven = NOT_GIVEN.includes(stage);
  const forTime = !!row.duration && !notGiven;
  const asked = request.duration;
  const once = !fill && !forTime;
  return {
    stage,
    above: page ? { before: page } : { before, computer, after },
    title: titleOf(request),
    below: belowOf(stage, row, request, now),
    by: page
      ? { before: `For ${agentOf(request)} on `, computer, after: `, ${endText(row.given || row.closed || row.asked, now)}` }
      : undefined,
    clock: clockOf(stage, row, fill, now),
    stop: canStop(row),
    command: once ? commandLabel(stage, row, asked, now) : undefined,
    reason: fill && !forTime ? FILL_REASONS[last?.reason ?? ""] : undefined,
    log: forTime ? logOf(row, request, now) : undefined,
    why: request.why,
    kept: keptNote(row, request, stage),
  };
}

/** Everything a request without checked words may say: its computer, when, and how it stands. */
export interface VeiledFace {
  above: string;
  title: string;
  below?: string;
  /** When its computer was removed only the time and the result stay, and nothing can be compared any more. */
  removed: boolean;
  refuse: boolean;
  stop: boolean;
  kept?: KeptNote;
}

export function veiledFace({ row, computer, veil }: KnownRow, now: number): VeiledFace {
  const removed = veil === "removed";
  const stage = stageOf(row, false);
  const waits = stage === "waiting" && !removed;
  const left = secondsLeft(row, now);
  return {
    above: isInUse(row) && !removed ? "A key is in use on" : "Request from",
    title: computer,
    below: removed
      ? `${endText(row.given || row.asked, now)} · ${wordOf(row, now)}`
      : waits
        ? undefined
        : left
          ? leftText(left)
          : wordOf(row, now, undefined, false),
    removed,
    refuse: waits,
    stop: !removed && canStop(row),
    kept: keptNote(row, undefined, stage),
  };
}

/** How it stands, in a list. The same words as on its receipt. uses: also how often it was used. */
function wordOf(row: KeyRequestRow, now: number, request?: SignedRequest, uses = true): string {
  const fill = isFill(request);
  const stage = stageOf(row, fill);
  const run = row.runs.at(-1);
  switch (stage) {
    case "waiting":
      return "Waiting for you";
    case "sent":
      return "Not started yet";
    case "live":
      return leftText(secondsLeft(row, now), true);
    case "still":
      return `${overWord(row)} · Still running`;
    case "stopped":
    case "over":
      return `${overWord(row)}${uses ? ` · ${usageText(row)}` : ""}`;
    case "running":
      return "Running";
    case "worked":
    case "failed":
      return run ? runText(run, now, request) : usageText(row);
    case "unknown":
      return "May have been used";
    case "filled":
      return `Filled${run ? pressText(run, request) : ""}`;
    case "self":
      return "Signed in yourself";
    case "partly":
      return "Partly filled";
    case "unused":
      return fill ? "Not filled" : "Did not run";
    case "refused":
      return "Refused";
    case "expired":
      return "Ran out";
    case "ended":
      return "Ended";
  }
}

export interface KeyRowFace {
  id: string;
  title: KeyTitle;
  icon: "time" | "command" | "site" | "computer";
  about: string;
  /** Who and when, and how it stands. */
  end: string;
  /** It waits for the person, or is in use. */
  hot: boolean;
  stop: boolean;
  /** What a screen reader hears for Stop, which stands once in every row. */
  stopLabel: string;
  share?: number;
}

/** One row of the requests, or with use of what is in use. */
export function rowFace(known: KnownRow, now: number, use = false): KeyRowFace {
  const { row, computer, request } = known;
  const fill = isFill(request);
  const stage = stageOf(row, fill);
  const inUse = IN_USE.includes(stage);
  const waits = stage === "waiting";
  const left = secondsLeft(row, now);
  const face = { id: row.id, hot: (waits || inUse) && known.veil !== "removed", stop: canStop(row) && known.veil !== "removed" };
  const share = left ? Math.min(1, left / row.duration) : undefined;
  const when = endText(row.given || row.asked, now);
  if (!request) {
    const about = known.veil === "removed" ? "Removed" : waits ? "Asks for a key" : inUse ? "Uses a key" : "Asked for a key";
    const word = wordOf(row, now, undefined, known.veil === "removed");
    const end = use ? word : `${when} · ${word}`;
    return { ...face, title: { text: computer }, icon: "computer", about, end, stopLabel: `Stop uses on ${computer}`, share };
  }
  const title = titleOf(request);
  const duration = (row.given && row.duration ? row.duration : row.given ? 0 : request.duration) as Duration;
  const from = `${agentOf(request)} on ${computer}`;
  const word = wordOf(row, now, request);
  const first = commandOf(request).split("\n");
  let until = "";
  if (row.given && duration) {
    if (stage === "live") until = `until ${endText(endOf(row), now)}`;
    else until = use ? `until ${endedAt(row, now)}` : historyEnd(row, now);
  }
  // In history the end stands behind the start, in the line that is never cut.
  const span = until ? (use ? `, ${until}` : "") : duration ? `, ${FULL[duration]}` : "";
  const about = fill
    ? `${title.before ? `${siteText(request.site)} · ` : ""}${thingsText(request.fields)}${span}`
    : duration
      ? `Any command${use ? ` by ${from}` : span}`
      : `${first[0]}${first.length > 1 ? " …" : ""}`;
  const end = use ? (duration && !fill ? word : `${from} · ${word}`) : `${from}, ${when}${until && ` ${until}`} · ${word}`;
  const icon = fill ? "site" : duration ? "time" : "command";
  return { ...face, title, icon, about, end, stopLabel: `Stop uses of ${siteText(request.site) || title.text}`, share };
}

/** Those that wait first, then the newest. */
export const requestRows = (rows: readonly KnownRow[]): KnownRow[] =>
  [...rows].sort((a, b) => Number(b.row.state === "waiting") - Number(a.row.state === "waiting") || b.row.asked - a.row.asked);

/** What is in use: open permissions first, then what still runs. Nothing of a removed computer, which nobody hears from. */
export function inUseRows(rows: readonly KnownRow[]): KnownRow[] {
  const used = rows.filter((known) => known.veil !== "removed" && isInUse(known.row));
  return used.sort((a, b) => Number(open(b.row)) - Number(open(a.row)) || b.row.given - a.row.given);
}
