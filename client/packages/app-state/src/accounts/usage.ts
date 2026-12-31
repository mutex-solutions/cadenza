// Account totals and the same warning in Settings and the library. An absent limit is unknown, not zero.
import type { Client, SyncEngine } from "@cadenza/app-transport";
import type { Usage } from "@cadenza/app-transport/api";
import { restoreDays } from "../artifact/remove.ts";

type Totals = Pick<Usage, "artifacts" | "bytes" | "machines"> & Partial<Usage>;
/** 12,345 or 1.5. By hand: toLocaleString takes a phone some milliseconds each time, and the library shows these as it opens. */
const number = (n: number) =>
  n
    .toFixed(n >= 100 ? 0 : 1)
    .replace(/\.0$/, "")
    .replace(/\B(?=(\d{3})+$)/g, ",");
const units = ["B", "KB", "MB", "GB", "TB", "PB"];
const scale = (bytes: number) => Math.min(units.length - 1, Math.floor(Math.log2(Math.max(1, bytes)) / 10));

function size(bytes: number, unit = scale(bytes)) {
  return `${number(bytes / 1024 ** unit)}\u00a0${units[unit]}`;
}

function storage(used: number, limit: number) {
  const unit = scale(limit);
  const max = size(limit, unit);
  const amount = number(used / 1024 ** unit);
  // Rounding in the limit's unit must not turn a little space used or left into none.
  if (used !== limit && size(used, unit) === max) {
    const diff = Math.abs(limit - used);
    return `${diff === 1 ? "1\u00a0byte" : size(diff)} ${used < limit ? "left of" : "over"} ${max}`;
  }
  return `${used > 0 && amount === "0" ? size(used) : amount} of ${max}`;
}

function line(label: string, used: number, limit: number | undefined, files = false) {
  const value = limit
    ? files
      ? storage(used, limit)
      : `${number(used)} of ${number(limit)}`
    : `${files ? size(used) : number(used)}${limit === 0 ? " · No limit" : ""}`;
  const percent = limit ? Math.min(100, (100 * used) / limit) : null;
  return { label, value, percent };
}

/** From this share of a limit on, in percent, it is said. */
const NEARLY = 80;

const labels = ["Artifacts", "Stored files"] as const;
export const pendingUsage = labels.map((label) => ({ label, value: "—", percent: null }));

/** What an account stores and how near its limits it is, in words. */
export function accountUsage(u: Totals) {
  const rows = [line(labels[0], u.artifacts, u.max_artifacts), line(labels[1], u.bytes, u.max_bytes, true)];
  const near = (n: number) => (rows[n]?.percent ?? 0) >= NEARLY;
  const high = rows.reduce((a, b) => ((a.percent ?? 0) >= (b.percent ?? 0) ? a : b));
  const percent = high.percent ?? 0;
  const label = rows.every((r) => r.percent === 100) ? "Artifacts and stored files" : high.label;
  const [used, max] = [size(u.bytes), u.max_bytes ? size(u.max_bytes) : ""];
  const warning = percent < NEARLY ? "" : `${label}: ${percent >= 100 ? "limit reached" : `${Math.floor(percent)}% used`}`;
  // A deleted artifact is off the number at once; its files go with it for good only later.
  const later = u.max_bytes ? ` Their files count for ${restoreDays} more days.` : "";
  const room = u.max_artifacts || u.max_bytes ? `Delete artifacts you no longer need.${later}` : "";
  return {
    rows,
    used,
    /** "1.2 GB of 10 GB"; what is used alone without a limit. Never "10 GB of 10 GB" while some is left. */
    storage: !max ? used : used === max && u.bytes !== u.max_bytes ? rows[1]?.value : `${used} of ${max}`,
    /** Which limits are nearly used up. */
    near: { artifacts: near(0), bytes: near(1) },
    notice: warning && `${warning}.`,
    reminder: warning && `${warning} · Settings`,
    room,
    hint: "Your artifacts, drafts and the files they use count here." + (room ? ` ${room}` : ""),
    other: (publicMode = false, admin = false) => otherLimits(u.limits, publicMode, admin),
  };
}

function otherLimits(l: Usage["limits"], publicMode: boolean, admin: boolean) {
  const other: string[] = [];
  function rate(n: number | undefined, action: string, period: string) {
    if (n) other.push(`${action}: ${number(n)} ${period}`);
  }
  if (publicMode && admin) rate(l?.invites_per_day, "Invite people to join", "a day");
  if (publicMode) {
    rate(l?.share_invites_per_day, "Share by email", "a day");
    rate(l?.copies_per_hour, "Send a copy or share", "an hour");
    rate(l?.repeat_per_hour, "Send again", "an hour");
    rate(l?.comments_per_minute, "Comments on others’ artifacts", "a minute");
    rate(l?.versions_per_minute, "Versions on others’ artifacts", "a minute");
  }
  if (l?.streams) other.push(`${number(l.streams)} live connections at once`);
  return other;
}

export type UsageView = ReturnType<typeof accountUsage>;

/** A source may be offline or too old for usage. Ask again on resync, ignoring late answers. */
export function watchUsage(client: Client, onChange: SyncEngine["onChange"] | undefined, show: (usage: UsageView | null) => void) {
  let turn = 0;
  const load = () => {
    const mine = ++turn;
    void client
      .call("usage")
      .catch(() => undefined)
      .then((u) => {
        if (turn === mine) show(u && typeof u.artifacts === "number" && typeof u.bytes === "number" ? accountUsage(u) : null);
      });
  };
  const stop = onChange?.((event) => {
    if (!event) load();
  });
  load();
  return {
    load,
    stop: () => {
      turn++;
      stop?.();
    },
  };
}
