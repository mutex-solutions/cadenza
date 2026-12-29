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
    // What the CLI sends for an agent without a name.
    case "other":
      return "Agent";
    default:
      return agent || "Agent";
  }
}

/** The mark beside an agent's name: its own, or the one for an agent nobody knows. */
export const agentMark = (agent?: string): { mark: "agent"; agent: string } | { mark: "unknown"; agent?: undefined } =>
  agent && agent !== "other" ? { mark: "agent", agent } : { mark: "unknown" };

/** Short relative time, e.g. "now", "5 min", "3 h", "2 d", or after a week the day on this device's clock, "2026-12-09". */
export function timeAgo(ms: number, now: number = Date.now()): string {
  const s = Math.max(0, Math.round((now - ms) / 1000));
  if (s < 45) return "now";
  const m = Math.round(s / 60);
  if (m < 60) return `${m} min`;
  const h = Math.round(m / 60);
  if (h < 24) return `${h} h`;
  const d = Math.round(h / 24);
  if (d < 7) return `${d} d`;
  const day = new Date(ms);
  return [day.getFullYear(), day.getMonth() + 1, day.getDate()].map((n) => String(n).padStart(2, "0")).join("-");
}

/** A time as a phrase: "just now", "4 min ago", or a date when it's over a week. */
export function agoText(ms: number, now: number = Date.now()): string {
  const t = timeAgo(ms, now);
  return t === "now" ? "just now" : /^\d{4}-/.test(t) ? t : `${t} ago`;
}

/**
 * When something was, as short as a row has room for: "Just now", "4 min", "2 h", "Yesterday", "7 Dec", with the year when
 * it is another. In a sentence of its own (`ago`) it says when: "4 min ago". A number stays with its unit.
 */
export function whenShort(ms: number, ago = false, now: number = Date.now()): string {
  const min = Math.floor(Math.max(0, now - ms) / 60_000);
  if (min < 1) return "Just now";
  if (min < 24 * 60) return (min < 60 ? `${min}\u00a0min` : `${Math.floor(min / 60)}\u00a0h`) + (ago ? "\u00a0ago" : "");
  const day = new Date(ms);
  const today = new Date(now);
  const before = new Date(today.getFullYear(), today.getMonth(), today.getDate() - 1);
  if (ms >= before.getTime()) return "Yesterday";
  const year = day.getFullYear() === today.getFullYear() ? "" : `\u00a0${day.getFullYear()}`;
  return `${day.getDate()}\u00a0${MONTHS[day.getMonth()]}${year}`;
}

export const MONTH_NAMES = "January February March April May June July August September October November December".split(" ");
export const MONTHS = MONTH_NAMES.map((m) => m.slice(0, 3));

/**
 * A day on this device's clock, "Dec 9" or "December 9", with its year when `now` is in another. By hand: toLocaleDateString makes a new formatter each time, and
 * a long list asks for the day of every row at each key press.
 */
export function monthDay(ms: number, month: "short" | "long", now = ms): string {
  const d = new Date(ms);
  const year = d.getFullYear();
  return `${(month === "short" ? MONTHS : MONTH_NAMES)[d.getMonth()]} ${d.getDate()}${year === new Date(now).getFullYear() ? "" : `, ${year}`}`;
}
