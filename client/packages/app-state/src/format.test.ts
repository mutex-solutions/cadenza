import { describe, expect, it } from "vitest";
import { agentLabel, repoName, statusLabel, timeAgo } from "./format.ts";
import { clock, dayText, momentText, postLabel, spellCode } from "./exactFormat.ts";
import { fileSize } from "./fileSize.ts";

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
    expect(timeAgo(0, now)).toBe("1970-01-01");
    expect(fileSize(500)).toBe("500 B");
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
