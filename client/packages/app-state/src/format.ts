/** Plain words for thread statuses. */
export function statusLabel(status: string): string {
  switch (status) {
    case "active":
      return "Working";
    case "changes_requested":
      return "Changes requested";
    case "ready":
      return "Ready to review";
    case "approved":
      return "Approved";
    case "archived":
      return "Archived";
    default:
      return status;
  }
}

/** A repo's short name: `https://github.com/acme/shop-web.git` → `shop-web`. */
export function repoName(repo: string): string {
  const name = repo
    .replace(/[/\s]+$/, "")
    .split(/[/:]/)
    .pop()
    ?.replace(/\.git$/, "");
  return name || repo;
}

/** Display names for agent ids the server sends. */
export function agentLabel(agent: string): string {
  switch (agent) {
    case "claude-code":
    case "claude":
      return "Claude Code";
    case "codex":
      return "Codex";
    case "gemini":
      return "Gemini";
    case "hermes":
      return "Hermes";
    case "cursor":
      return "Cursor";
    case "opencode":
      return "OpenCode";
    case "dsh":
      return "DeepSeek Harness";
    default:
      return agent || "Agent";
  }
}

/** Short relative time, e.g. "now", "5 min", "3 h", "2 d", or a date. */
export function timeAgo(ms: number, now: number = Date.now()): string {
  const s = Math.max(0, Math.round((now - ms) / 1000));
  if (s < 45) return "now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h`;
  const d = Math.round(h / 24);
  if (d < 7) return `${d} d`;
  return new Date(ms).toISOString().slice(0, 10);
}

/** A time as a phrase: "just now", "4 min ago", or a date when it's over a week. */
export function agoText(ms: number, now: number = Date.now()): string {
  const t = timeAgo(ms, now);
  return t === "now" ? "just now" : /^\d{4}-/.test(t) ? t : `${t} ago`;
}

const MONTH_NAMES = "January February March April May June July August September October November December".split(" ");
const MONTHS = MONTH_NAMES.map((m) => m.slice(0, 3));

/**
 * A day on this device's clock, "Dec 9" or "December 9". By hand: toLocaleDateString makes a new formatter each time, and
 * a long list asks for the day of every row at each key press.
 */
export function monthDay(ms: number, month: "short" | "long"): string {
  const d = new Date(ms);
  return `${(month === "short" ? MONTHS : MONTH_NAMES)[d.getMonth()]} ${d.getDate()}`;
}

/** A day nobody can take for another, e.g. "5 Jan 2027": the server's own day (UTC), as its emails and messages write it. */
/** A date or time that never breaks at the end of a line. */
export const unbroken = (s: string): string => s.replaceAll(" ", "\u00a0");

export function dayText(ms: number, now?: number): string {
  const d = new Date(ms);
  const day = `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  return now !== undefined && d.getUTCFullYear() === new Date(now).getUTCFullYear() ? day : `${day} ${d.getUTCFullYear()}`;
}

/** A moment on this device's clock, e.g. "5 Jan 2027, 09:05". */
export function momentText(ms: number): string {
  const d = new Date(ms);
  const two = (n: number) => String(n).padStart(2, "0");
  return `${d.getDate()} ${MONTHS[d.getMonth()]} ${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** Human file size, e.g. "1.2 MB". */
export function fileSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  const units = ["KB", "MB", "GB"];
  let v = bytes / 1024;
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v < 10 ? v.toFixed(1) : Math.round(v)} ${units[i]}`;
}

/** Video time as m:ss. */
export function clock(ms: number): string {
  const total = Math.max(0, Math.floor(ms / 1000));
  return `${Math.floor(total / 60)}:${String(total % 60).padStart(2, "0")}`;
}

/**
 * How a post is named in pickers: "Version 2 · Layout"; a title that already says "Version 2" is used as is.
 * @internal Exported for its tests.
 */
export function postLabel(seq: number, title: string): string {
  const t = title.trim();
  if (/^(round|version)\b/i.test(t)) return t;
  return t ? `Version ${seq} · ${t}` : `Version ${seq}`;
}

/** A code as a screen reader should say it: character by character, with a pause between its groups. */
export const spellCode = (code: string): string =>
  code
    .split(/[\s-]+/)
    .map((group) => [...group].join(" "))
    .join(", ");
