import { expect, it, vi } from "vitest";
import { accountUsage } from "./usage.ts";

const gb = 1024 ** 3;
const base = { artifacts: 312, max_artifacts: 10000, bytes: Math.floor(0.4 * gb), max_bytes: 2 * gb, machines: 0 };
it("uses the limit's unit, without rounding a near-full store to full", () => {
  const u = accountUsage(base);
  expect(u.rows.map((r) => r.value)).toEqual(["312 of 10,000", "0.4 of 2\u00a0GB"]);
  expect(u.notice).toBe("");
  expect(accountUsage({ ...base, bytes: 2 * gb - 1 }).rows[1]?.value).not.toBe("2 of 2\u00a0GB");
});
it("warns at four fifths, shows the fuller limit and caps the bar", () => {
  expect(accountUsage({ ...base, artifacts: 7999 }).notice).toBe("");
  expect(accountUsage({ ...base, artifacts: 8000 }).notice).toContain("80%");
  const full = accountUsage({ ...base, artifacts: 8500, bytes: 3 * gb });
  expect(full.notice).toContain("Stored files");
  expect(full.rows[1]?.percent).toBe(100);
});
it("distinguishes old answers from no limit and omits unknown rates", () => {
  const u = accountUsage({ ...base, max_artifacts: 0, max_bytes: 0 });
  expect(u.rows.every((r) => r.percent === null && r.value.includes("No limit"))).toBe(true);
  expect(u.notice).toBe("");
  expect(u.other(true, true)).toEqual([]);
  expect(accountUsage({ artifacts: 1, bytes: 2, machines: 0 }).rows.map((r) => r.value)).toEqual(["1", "2\u00a0B"]);
});

it("uses only rates supplied by the source", () => {
  const limits = {
    streams: 75,
    copies_per_hour: 0,
    invites_per_day: 0,
    share_invites_per_day: 0,
    repeat_per_hour: 0,
    comments_per_minute: 18,
    versions_per_minute: 0,
  };
  expect(accountUsage({ ...base, limits }).other(true, false)).toEqual([
    "Comments on others’ artifacts: 18 a minute",
    "75 live connections at once",
  ]);
});

it("shows only streams on Local and keeps invitations to join for Public admins", () => {
  const limits = {
    streams: 77,
    invites_per_day: 7,
    share_invites_per_day: 9,
    copies_per_hour: 60,
    repeat_per_hour: 2,
    comments_per_minute: 23,
    versions_per_minute: 12,
  };
  const { other } = accountUsage({ ...base, limits });
  expect(other(false, true)).toEqual(["77 live connections at once"]);
  expect(other(true, true)).toEqual(["Invite people to join: 7 a day", ...other(true, false)]);
  expect(other(true, false)).toHaveLength(6);
});

it.each([
  [gb / 4, "0.3 of 2\u00a0GB"],
  [179720, "176\u00a0KB of 2\u00a0GB"],
  [2 * gb - 1, "1\u00a0byte left of 2\u00a0GB"],
  [2 * gb + 512, "512\u00a0B over 2\u00a0GB"],
  [2 * gb, "2 of 2\u00a0GB"],
] as const)("keeps units together and distinguishes %i bytes from empty and full", (bytes, value) => {
  expect(accountUsage({ ...base, bytes }).rows[1]?.value).toBe(value);
});

it("names both full limits", () => {
  expect(accountUsage({ ...base, artifacts: 10001, bytes: 2 * gb }).notice).toBe("Artifacts and stored files: limit reached.");
});

it("only suggests making room when a limit applies and says when it takes effect", () => {
  const small = { artifacts: 25, bytes: 179720, machines: 0 };
  for (const u of [small, { ...small, max_artifacts: 0, max_bytes: 0 }]) {
    expect(accountUsage(u).hint).not.toContain("Delete artifacts");
    expect(accountUsage(u).rows[1]?.value).toContain("176\u00a0KB");
  }
  // The number falls at once, the files are kept for a while.
  expect(accountUsage({ ...small, max_bytes: gb }).hint).toMatch(
    /Delete artifacts you no longer need\. Their files count for 7 more days\.$/,
  );
  expect(accountUsage({ ...small, max_artifacts: 25 }).hint).toMatch(/Delete artifacts you no longer need\.$/);
});

it("writes numbers as English does, without asking the system: a phone needs milliseconds for each while it starts", () => {
  const asked = vi.spyOn(Number.prototype, "toLocaleString");
  const mb = 1024 ** 2;
  const values = [0, 1, 12.04, 12.25, 99.94, 99.96, 100.5, 999.5, 1000, 9999.5, 123456, 1234567, 12345678.9];
  const said = values.map((n) => accountUsage({ ...base, artifacts: n }).rows[0]?.value.split(" of ")[0]);
  const sizes = [mb / 4, 1.25 * mb, 99.95 * mb, 1023.9 * mb].map(
    (bytes) => accountUsage({ artifacts: 1, bytes, machines: 0 }).rows[1]?.value,
  );
  expect(asked).not.toHaveBeenCalled();
  asked.mockRestore();
  expect(said).toEqual(values.map((n) => n.toLocaleString("en-US", { maximumFractionDigits: n >= 100 ? 0 : 1 })));
  expect(sizes).toEqual(["256\u00a0KB", "1.3\u00a0MB", "100\u00a0MB", "1,024\u00a0MB"]);
});

it("says what is stored in one value, and never that all is used while some is left", () => {
  const GB = 1024 ** 3;
  const stored = (bytes: number, max_bytes: number) =>
    accountUsage({ artifacts: 1, machines: 0, bytes, max_bytes }).storage?.replaceAll("\u00a0", " ");
  expect(stored(1.2 * GB, 10 * GB)).toBe("1.2 GB of 10 GB");
  expect(stored(1.2 * GB, 0)).toBe("1.2 GB");
  expect(stored(300 * 1024 ** 2, 10 * GB)).toBe("300 MB of 10 GB");
  expect(stored(10 * GB, 10 * GB)).toBe("10 GB of 10 GB");
  expect(stored(10 * GB - 1, 10 * GB)).toBe("1 byte left of 10 GB");
});
