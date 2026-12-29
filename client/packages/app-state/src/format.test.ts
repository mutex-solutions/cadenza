import { afterEach, describe, expect, it, vi } from "vitest";
import { dayLabel } from "./accounts/admin.ts";
import { agentLabel, agoText, monthDay, repoName, statusLabel, timeAgo, whenShort } from "./format.ts";
import { clock, dayText, madeDay, momentText, postLabel, spellCode } from "./exactFormat.ts";
import { fileSize } from "./fileSize.ts";
import { dayKey } from "./library/spots.ts";

describe("format", () => {
  it("spells a code for a screen reader, with a pause between its groups", () => {
    expect(spellCode("KQ7-4XM")).toBe("K Q 7, 4 X M");
    expect(spellCode("123 456")).toBe("1 2 3, 4 5 6");
  });
  it("labels statuses and agents in plain words", () => {
    expect(statusLabel("changes_requested")).toBe("Changes requested");
    expect(statusLabel("ready")).toBe("Ready to review");
    expect(statusLabel("weird")).toBe("weird");
    expect(agentLabel("claude-code")).toBe("Claude Code");
    expect(agentLabel("opencode")).toBe("OpenCode");
    expect(agentLabel("dsh")).toBe("DeepSeek Harness");
    expect(agentLabel("")).toBe("Agent");
    expect(agentLabel("aider")).toBe("aider");
    expect(repoName("https://github.com/acme/shop-web.git")).toBe("shop-web");
    expect(repoName("git@github.com:acme/payments-api.git")).toBe("payments-api");
    expect(repoName("cadenza")).toBe("cadenza");
  });
  it("formats times and sizes", () => {
    const now = 10_000_000_000;
    expect(timeAgo(now - 10_000, now)).toBe("now");
    expect(timeAgo(now - 5 * 60_000, now)).toBe("5 min");
    expect(timeAgo(now - 3 * 3600_000, now)).toBe("3 h");
    expect(timeAgo(now - 2 * 86400_000, now)).toBe("2 d");
    expect(timeAgo(new Date(1970, 0, 5).getTime(), now)).toBe("1970-01-05");
    expect(fileSize(500)).toBe("500 B");
    expect(fileSize(1024)).toBe("1.0 KB");
    expect(fileSize(1536)).toBe("1.5 KB");
    expect(fileSize(50 * 1024 * 1024)).toBe("50 MB");
    expect(clock(65_400)).toBe("1:05");
  });
  it("writes a day so nobody reads the month for the day", () => {
    expect(dayText(Date.UTC(2027, 0, 5, 12))).toBe("5 Jan 2027");
    expect(dayText(Date.UTC(2026, 11, 28, 23, 59))).toBe("28 Dec 2026");
  });
  it("writes a moment on this device's clock, so two of one day differ", () => {
    expect(momentText(new Date(2027, 0, 5, 9, 5).getTime())).toBe("5 Jan 2027, 09:05");
    expect(momentText(new Date(2027, 0, 5, 17, 0).getTime())).toBe("5 Jan 2027, 17:00");
  });
  it("names posts without doubling Round", () => {
    expect(postLabel(2, "layout")).toBe("Version 2 · layout");
    expect(postLabel(2, "Version 2: layout")).toBe("Version 2: layout");
    expect(postLabel(3, "round 3 fixes")).toBe("round 3 fixes");
    expect(postLabel(4, "Roundup of changes")).toBe("Version 4 · Roundup of changes");
    expect(postLabel(5, "  ")).toBe("Version 5");
  });
});

describe("whenShort", () => {
  const at = (...t: [number, number, number, number, number]) => new Date(...t).getTime();
  const now = at(2026, 11, 28, 10, 0);
  it.each<[string, string, number]>([
    ["Just now", "Just now", now - 59_000],
    // A server's clock may run ahead.
    ["Just now", "Just now", now + 60_000],
    ["1 min", "1 min ago", now - 60_000],
    ["59 min", "59 min ago", now - 59 * 60_000],
    ["2 h", "2 h ago", now - 2 * 3_600_000],
    ["23 h", "23 h ago", now - 23 * 3_600_000],
    ["Yesterday", "Yesterday", at(2026, 11, 27, 0, 0)],
    ["26 Dec", "26 Dec", at(2026, 11, 26, 23, 59)],
    ["31 Dec 2025", "31 Dec 2025", at(2025, 11, 31, 12, 0)],
  ])("says %s, or %s", (short, ago, ms) => {
    const plain = (s: string) => s.replaceAll("\u00a0", " ");
    expect(plain(whenShort(ms, false, now))).toBe(short);
    expect(plain(whenShort(ms, true, now))).toBe(ago);
    // A number never ends a line without its unit.
    expect(whenShort(ms, true, now)).not.toMatch(/\d /);
  });
});

describe("a day on the reader's own clock", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  });
  const later = Date.parse("2026-12-28T12:00:00Z");
  it.each([
    // [zone, moment, its day there]
    ["Asia/Ho_Chi_Minh", "2026-12-09T16:59:59Z", "2026-12-09"],
    ["Asia/Ho_Chi_Minh", "2026-12-09T17:00:00Z", "2026-12-10"],
    ["Asia/Ho_Chi_Minh", "2026-12-09T23:59:59Z", "2026-12-10"],
    ["Asia/Ho_Chi_Minh", "2025-12-31T17:00:00Z", "2026-01-01"],
    ["America/Los_Angeles", "2026-12-10T07:59:59Z", "2026-12-09"],
    ["America/Los_Angeles", "2026-12-10T08:00:00Z", "2026-12-10"],
    // Summer time begins on 8 March and ends on 1 November: midnight is at 8:00 UTC, then at 7:00, then at 8:00 again.
    ["America/Los_Angeles", "2026-03-08T07:59:59Z", "2026-03-07"],
    ["America/Los_Angeles", "2026-03-08T08:00:00Z", "2026-03-08"],
    ["America/Los_Angeles", "2026-03-09T06:59:59Z", "2026-03-08"],
    ["America/Los_Angeles", "2026-03-09T07:00:00Z", "2026-03-09"],
    ["America/Los_Angeles", "2026-11-02T07:59:59Z", "2026-11-01"],
    ["America/Los_Angeles", "2026-11-02T08:00:00Z", "2026-11-02"],
  ])("in %s, %s is %s", (zone, moment, day) => {
    vi.stubEnv("TZ", zone);
    const ms = Date.parse(moment);
    const [year = "", month, date] = day.split("-");
    const short = new Date(Number(year), Number(month) - 1).toLocaleDateString("en-US", { month: "short" });
    const words = `${Number(date)} ${short}`;
    expect(dayLabel(ms, later)).toBe(`${words} ${year}`);
    expect(monthDay(ms, "short")).toBe(`${short} ${Number(date)}`);
    expect(dayKey(ms, later)).toBe(`d:${year}-${month}`);
    // The phone's engine knows fewer zones by name: these ask for none.
    vi.stubGlobal("Intl", undefined);
    expect(timeAgo(ms, later)).toBe(day);
    expect(agoText(ms, later)).toBe(day);
    expect(madeDay(ms, later)).toBe(year === "2026" ? words : `${words} ${year}`);
  });
  it.each([
    // [zone, half past midnight there, the first moment of today, the first of yesterday]
    ["Asia/Ho_Chi_Minh", "2026-12-09T17:30:00Z", "2026-12-09T17:00:00Z", "2026-12-08T17:00:00Z"],
    ["America/Los_Angeles", "2026-12-10T08:30:00Z", "2026-12-10T08:00:00Z", "2026-12-09T08:00:00Z"],
    // Yesterday had 23 hours, then 25.
    ["America/Los_Angeles", "2026-03-09T07:30:00Z", "2026-03-09T07:00:00Z", "2026-03-08T08:00:00Z"],
    ["America/Los_Angeles", "2026-11-02T08:30:00Z", "2026-11-02T08:00:00Z", "2026-11-01T07:00:00Z"],
  ])("in %s at %s, today and yesterday begin at midnight", (zone, now, today, yesterday) => {
    vi.stubEnv("TZ", zone);
    const [at, first, before] = [Date.parse(now), Date.parse(today), Date.parse(yesterday)];
    const heads = [first, first - 1, before, before - 1].map((ms) => dayKey(ms, at));
    expect(heads).toEqual(["d:today", "d:yesterday", "d:yesterday", "d:week"]);
    const words = [first, first - 1, before, before - 1].map((ms) => dayLabel(ms, at));
    expect(words).toEqual(["today", "yesterday", "yesterday", "2 days ago"]);
  });
  it("leaves out the year when it is this one for the reader", () => {
    const newYear = Date.parse("2026-12-31T18:00:00Z");
    vi.stubEnv("TZ", "Asia/Ho_Chi_Minh");
    expect(madeDay(newYear, newYear)).toBe("1 Jan");
    expect(madeDay(newYear, later)).toBe("1 Jan 2027");
    vi.stubEnv("TZ", "America/Los_Angeles");
    expect(madeDay(newYear, later)).toBe("31 Dec");
  });
  it.each(["Asia/Ho_Chi_Minh", "America/Los_Angeles"])("in %s, a day something ends is the server's (UTC)", (zone) => {
    vi.stubEnv("TZ", zone);
    for (const time of ["00:00:00", "23:59:59"]) {
      const ms = Date.parse(`2026-12-31T${time}Z`);
      expect(dayText(ms)).toBe("31 Dec 2026");
      expect(dayText(ms, later)).toBe("31 Dec");
    }
  });
});
