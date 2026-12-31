import { describe, expect, it } from "vitest";
import type { KeyRequestRow } from "@cadenza/app-transport/keysApi";
import { keyRow, keyRun, NOW, signedRequest, signIn } from "../test/keys.ts";
import { endText } from "./times.ts";
import type { KnownRow } from "./known.ts";
import type { SignedRequest } from "./parts.ts";
import { canStop, faceOf, inUseRows, requestRows, rowFace, usageText, veiledFace } from "./receipt.ts";

const local = (seconds: number) =>
  new Date(seconds * 1000).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" }).replaceAll(" ", "\u00a0");
const timed = signedRequest({ duration: 900, argv: ["git", "push"], program: "/usr/bin/git", why: "release v2" });
const given = { state: "live", given: NOW, duration: 900, until: NOW + 900 };
const over = { ...given, state: "closed", result: "over", closed: NOW + 900 };
const once = { state: "closed", result: "consumed", given: NOW, closed: NOW };
const known = (request: SignedRequest, change: Partial<KeyRequestRow>): KnownRow => ({
  row: keyRow(request, change),
  computer: "Studio",
  request,
});
const face = (request: SignedRequest, change: Partial<KeyRequestRow>, now = NOW) => faceOf(known(request, change), request, now);
const above = (request: SignedRequest, change: Partial<KeyRequestRow>, now = NOW) => {
  const { before, computer = "", after = "" } = face(request, change, now).above;
  return before + computer + after;
};
const by = (request: SignedRequest, change: Partial<KeyRequestRow>) => {
  const { before = "", computer = "", after = "" } = face(request, change).by ?? {};
  return before + computer + after;
};
const word = (request: SignedRequest, change: Partial<KeyRequestRow>, now = NOW) =>
  rowFace(known(request, change), now).end.split(" · ").slice(1).join(" · ");

describe("the heading over the uses", () => {
  it.each<[string, Partial<KeyRequestRow>, string, boolean]>([
    ["nothing started", {}, "Not used", false],
    ["only starts that did not run", { did_not_run: 2, runs: [keyRun({ result: "did_not_run", launched: false })] }, "Not used", false],
    ["one that worked", { confirmed: 1, runs: [keyRun()] }, "Used once", true],
    ["three", { confirmed: 3 }, "Used 3 times", true],
    ["one that worked and one nobody reported", { confirmed: 1, unknown: 1 }, "Used at least once", true],
    ["three and two nobody reported", { confirmed: 3, unknown: 2 }, "Used at least 3 times", true],
    ["only one nobody reported", { unknown: 1 }, "May have been used", true],
    // The server hasn't counted it yet, but its start is in the list: Waiting counts too.
    ["a start without a report yet", { runs: [keyRun({ result: "unknown", launched: false, reported: 0 })] }, "May have been used", true],
    ["a launch whose end is lost", { confirmed: 1, runs: [keyRun({ result: "unknown" })] }, "Used once", true],
  ])("with %s", (_name, counts, usage, warns) => {
    expect(usageText(keyRow(timed, counts))).toBe(usage);
    // While it lives, after Stop with a command still running, and when it is over: the same words and the same warning.
    for (const change of [given, over, { ...over, result: "stopped", closed: NOW + 60 }]) {
      const seen = face(timed, { ...change, ...counts });
      expect([seen.log?.usage, seen.kept]).toEqual([usage, warns ? "one" : undefined]);
      if (change !== given) expect(word(timed, { ...change, ...counts })).toContain(usage);
    }
  });

  it("warns about them, or about the page, where the request had fields", () => {
    expect(face(signIn(), { ...once, confirmed: 1, runs: [keyRun()] }).kept).toBe("page");
    expect(face(signIn(), { ...once, unknown: 1 }).kept).toBe("many");
    expect(face(signedRequest({ fields: signIn().fields }), { ...once, confirmed: 1, runs: [keyRun()] }).kept).toBe("many");
  });
});

describe("a permission for a time", () => {
  it("shows the time left with Stop, until the very last second", () => {
    const seen = face(timed, given, NOW + 240);
    expect(above(timed, given)).toBe("In use by Claude Code on Studio");
    expect(seen.clock).toEqual({ big: "11 minutes left", small: `for any command, until ${local(given.until)}`, share: 660 / 900 });
    expect(face(timed, given, given.until)).toMatchObject({ stop: true, clock: { big: "Ending" } });
    expect(face(timed, given, NOW + 899)).toMatchObject({ stop: true, clock: { big: "1 minute left" } });
  });

  it.each([3600, 86400])("never says more is left than was chosen, with the reader %i seconds behind", (behind) => {
    const now = NOW - behind;
    const active = known(timed, given);
    expect.soft(face(timed, given, now).clock).toMatchObject({ big: "15 minutes left", share: 1 });
    expect.soft(rowFace(active, now, true)).toMatchObject({ end: "15 min left", share: 1 });
    expect.soft(veiledFace({ ...active, veil: "compare" }, now).below).toBe("15 minutes left");
  });

  it.each([-600, -60, 60, 600])("follows the server with the reader off by %i seconds", (offset) => {
    const now = given.until + offset;
    const active = known(timed, given);
    const running = known(timed, { ...over, given: NOW + 1, runs: [keyRun({ result: "running" })] });
    const big = offset > 0 ? "Ending" : offset === -60 ? "1 minute left" : "10 minutes left";
    expect(face(timed, given, now)).toMatchObject({ stop: true, clock: { big } });
    expect(veiledFace({ ...active, veil: "compare" }, now)).toMatchObject({ stop: true, below: big });
    expect(rowFace(active, now, true)).toMatchObject({ stop: true, end: big.replace(/minutes?/, "min") });
    expect(inUseRows([running, active, known(timed, over)])).toEqual([active, running]);
    expect(face(timed, over, now)).toMatchObject({ stop: false, below: `Any command, until ${endText(over.closed, now)}` });
    expect(rowFace(known(timed, over), now).end).toContain(`until ${endText(over.closed, now)}`);
  });

  it.each(["over", "stopped"])("shows the recorded closing time in history (%s), falling back to the scheduled end", (result) => {
    const until = new Date(2026, 11, 29, 14, 15).getTime() / 1000;
    for (const closed of [until - 2, 0]) {
      const row = known(timed, { ...over, result, asked: until - 900, given: until - 900, until, closed });
      const expected = closed ? `until ${local(closed)}` : `scheduled until ${local(until)}`;
      for (const now of [until - 600, until + 600]) {
        expect.soft(faceOf(row, timed, now).below).toContain(expected);
        expect.soft(rowFace(row, now).end).toContain(expected);
      }
    }
  });

  it("says Ending even with a command running until the server closes the request", () => {
    const running = { ...given, runs: [keyRun({ result: "running" })] };
    expect(word(timed, running, given.until)).toBe("Ending");
    expect(face(timed, running, given.until)).toMatchObject({ stop: true, clock: { big: "Ending" } });
  });

  it("stays in use without Stop while a command still runs", () => {
    const runs = [keyRun({ result: "running", argv: ["git", "push"], program: "/usr/bin/git" })];
    const stopped = { ...given, state: "closed", result: "stopped", closed: NOW + 240, confirmed: 1, runs };
    expect(face(timed, stopped, NOW + 240)).toMatchObject({ stage: "still", stop: false, kept: "one" });
    expect(face(timed, stopped, NOW + 240).clock).toEqual({
      big: "1 command still running",
      small: `Stopped ${local(NOW + 240)}, no new uses`,
    });
    expect(inUseRows([known(timed, stopped)])).toHaveLength(1);
    expect(face(timed, { ...over, runs }, NOW + 960).clock?.small).toBe(`Time over ${local(NOW + 900)}, no new uses`);
  });

  it.each(["lost", "ended"])("doesn't say Stopped where nobody stopped it (%s)", (result) => {
    const ended = { ...given, state: "closed", result, closed: NOW + 240 };
    const still = { ...ended, confirmed: 1, runs: [keyRun({ result: "running" })] };
    expect(above(timed, ended, NOW + 300)).toBe("Ended for Claude Code on Studio");
    expect(word(timed, ended, NOW + 300)).toContain("Ended · Not used");
    expect(word(timed, still, NOW + 300)).toBe("Ended · Still running");
    expect(face(timed, still, NOW + 300).clock?.small).toBe(`Ended ${local(NOW + 240)}, no new uses`);
  });

  it("says how long it had, and what was asked where nothing was given", () => {
    const stopped = { ...given, state: "closed", result: "stopped", closed: NOW + 240 };
    expect([above(timed, stopped, NOW + 300), face(timed, stopped, NOW + 300).below]).toEqual([
      "Stopped for Claude Code on Studio",
      `Any command, until ${local(stopped.closed)} (4 of 15 minutes)`,
    ]);
    expect([above(timed, over, NOW + 1000), face(timed, over, NOW + 1000).below]).toEqual([
      "Time over for Claude Code on Studio",
      `Any command, until ${local(given.until)}`,
    ]);
    const refused = { state: "closed", result: "refused", closed: NOW + 60 };
    expect(face(timed, refused)).toMatchObject({
      stage: "refused",
      below: "Asked for any command, for 15 minutes",
      command: "Planned command · Nothing ran",
      kept: undefined,
      log: undefined,
    });
  });

  it.each([
    ["refused", "Refused for Claude Code on Studio"],
    ["expired", "Request from Claude Code on Studio ran out"],
    ["ended", "Request from Claude Code on Studio ended"],
  ])("leaves out the time when the closing never arrived: %s", (result, text) => {
    const row = { state: "closed", result, closed: 0 };
    expect(above(timed, row)).toBe(text);
    expect(above(timed, row, NOW + 600)).toBe(text);
  });

  it("distinguishes a sign-in expiring without a recorded close from signing out", () => {
    const now = given.until + 60;
    const stopped = { ...given, state: "closed", result: "stopped" };
    const expired = known(timed, { ...stopped, closed: 0 });
    const signedOut = known(timed, { ...stopped, closed: NOW + 240 });
    const scheduled = `${endText(NOW, now)} scheduled until ${endText(given.until, now)}`;
    const actual = `until ${endText(NOW + 240, now)}`;
    expect.soft(rowFace(expired, now).end).toContain(scheduled);
    expect.soft(faceOf(expired, timed, now).below).toBe(`Any command, ${scheduled}`);
    expect.soft(rowFace(signedOut, now).end).toContain(`${endText(NOW, now)} ${actual}`);
    expect.soft(faceOf(signedOut, timed, now).below).toBe(`Any command, ${actual} (4 of 15 minutes)`);
  });

  it("leaves out how long it had where its closing never arrived", () => {
    const stopped = { ...given, state: "closed", result: "stopped" };
    const below = (closed: number, now: number) => face(timed, { ...stopped, closed }, now).below;
    for (const now of [NOW + 300, NOW + 6000]) {
      expect.soft(below(0, now)).toBe(`Any command, ${endText(NOW, now)} scheduled until ${endText(given.until, now)}`);
      expect.soft(below(NOW, now)).toBe(`Any command, until ${endText(NOW, now)} (0 of 15 minutes)`);
      expect.soft(below(NOW + 240, now)).toBe(`Any command, until ${endText(NOW + 240, now)} (4 of 15 minutes)`);
    }
  });

  it("reads its start before its end in history", () => {
    const seen = (change: Partial<KeyRequestRow>, request = timed) => {
      const { about, end } = rowFace(known(request, change), NOW + 300);
      return [about, end];
    };
    const [start, until] = [local(NOW), local(given.until)];
    const stopped = { ...given, state: "closed", result: "stopped" };
    const from = "Claude Code on Studio";
    expect.soft(seen(over)).toEqual(["Any command", `${from}, ${start} until ${until} · Time over · Not used`]);
    expect.soft(seen({ ...stopped, closed: NOW + 240 })[1]).toBe(`${from}, ${start} until ${local(NOW + 240)} · Stopped · Not used`);
    expect.soft(seen({ ...stopped, closed: 0 })[1]).toBe(`${from}, ${start} scheduled until ${until} · Stopped · Not used`);
    expect
      .soft(seen(over, signIn({ duration: 900 })))
      .toEqual(["Username and password", `${from}, ${start} until ${until} · Time over · Not used`]);
    // Not over yet, and never given: that one has only the time it was asked at.
    expect.soft(seen(given)).toEqual(["Any command", `${from}, ${start} until ${until} · 10 min left`]);
    const refused = { state: "closed", result: "refused", closed: NOW + 60 };
    expect.soft(seen(refused)).toEqual(["Any command, 15 minutes", `${from}, ${local(NOW)} · Refused`]);
  });

  it("keeps the end of a page in use beside what was given", () => {
    const row = known(signIn({ duration: 900 }), given);
    expect(rowFace(row, NOW + 300, true)).toMatchObject({
      about: `Username and password, until ${local(given.until)}`,
      end: "Claude Code on Studio · 10 min left",
    });
  });

  it("says of a long command that only its start is there", () => {
    const { log } = face(timed, { ...given, confirmed: 1, runs: [keyRun({ cut: true })] });
    expect(log?.items[0]?.about).toBe(`${local(NOW)} · Worked · Only its start is shown`);
  });

  it("names the file of a use by its whole path outside the system's folders", () => {
    const what = (run: object) => face(timed, { ...given, confirmed: 1, runs: [keyRun(run)] }).log?.items[0]?.what;
    expect(what({ program: "/tmp/gh" })).toBe("/tmp/gh pr list");
    expect(what({ program: "/usr/bin/sh" })).toBe("/usr/bin/sh pr list");
  });

  it("lists its uses, the newest first, with the ones that were not kept", () => {
    const runs = [
      keyRun({ attempt: 1, argv: [] }),
      keyRun({ attempt: 2, result: "failed", code: 1, argv: ["git", "push"], program: "/usr/bin/git" }),
      keyRun({ attempt: 3, result: "did_not_run", launched: false }),
      keyRun({ attempt: 4, result: "unknown", launched: false, at: NOW - 10, reported: 0 }),
      keyRun({ attempt: 5, result: "unknown", at: NOW - 100 }),
    ];
    const { log } = face(timed, { ...given, confirmed: 14, unknown: 1, did_not_run: 1, runs });
    expect(log?.items.map((i) => [i.what, i.about, i.bad])).toEqual([
      ["gh pr list", `${local(NOW - 100)} · Result unknown`, false],
      ["gh pr list", `${local(NOW - 10)} · Waiting`, false],
      ["gh pr list", `${local(NOW)} · Did not run`, true],
      ["git push", `${local(NOW)} · Failed, code 1`, true],
      [undefined, `${local(NOW)} · Worked`, false],
    ]);
    expect([log?.usage, log?.hidden]).toEqual(["Used at least 14 times", 11]);
  });
});

it("keeps the recorded end even when the reader is a day behind", () => {
  const day = { ...over, duration: 86400, until: NOW + 86400, closed: NOW + 86400 };
  const end = endText(day.until, NOW);
  expect(face(timed, day).below).toBe(`Any command, until ${end}`);
  expect(face(timed, day, day.until).below).toBe(`Any command, until ${local(day.until)}`);
  const stopped = { ...day, result: "stopped", closed: day.until - 600 };
  expect(face(timed, stopped).below).toContain(`until ${endText(stopped.closed, NOW)}`);
  expect(face(timed, { ...day, runs: [keyRun({ result: "running" })] }).clock?.small).toBe(`Time over ${end}, no new uses`);
});

describe("one use", () => {
  it.each(["sent", "live"])("offers Stop before the first use (%s)", (state) => {
    const row = known(signedRequest(), { state, given: NOW });
    expect(canStop(row.row)).toBe(true);
    expect(rowFace(row, NOW, true)).toMatchObject({ stop: true, hot: true });
    expect(veiledFace(row, NOW).stop).toBe(true);
    expect(inUseRows([row])).toEqual([row]);
  });

  it("can be stopped while it runs, and says how it was ended", () => {
    const run = (change: object, row: object = {}) => ({ ...once, confirmed: 1, runs: [keyRun(change)], ...row });
    const running = run({ result: "running" });
    expect(face(signedRequest(), running)).toMatchObject({ stop: true, clock: { big: "Running", small: "no new uses" } });
    const row = known(signedRequest(), running);
    expect([rowFace(row, NOW, true).stop, veiledFace({ ...row, veil: "compare" }, NOW).stop]).toEqual([true, true]);
    // Stop was pressed; its computer hasn't said yet that it ended.
    expect(face(signedRequest(), run({ result: "running" }, { result: "stopped" }))).toMatchObject({ stage: "running", stop: false });
    const ended = (reason: string) => face(signedRequest(), run({ result: "failed", code: 137, reason }, { result: "stopped" })).command;
    // A word that a later server may say reads as failed, never as running.
    expect(["stopped", "expired", "lost", "unheard", "", "later"].map(ended)).toEqual([
      "Stopped",
      "Ended with its time",
      "Ended with the agent or Cadenza on the computer",
      "Ended: Cadenza couldn’t check with the server",
      "Failed, code 137",
      "Failed, code 137",
    ]);
  });

  it.each<[string, Partial<KeyRequestRow>, string, string]>([
    [
      "running",
      { ...once, confirmed: 1, runs: [keyRun({ result: "running" })] },
      `In use by Claude Code on Studio, since ${local(NOW)}`,
      "Running",
    ],
    ["worked", { ...once, confirmed: 1, runs: [keyRun()] }, `Used once by Claude Code on Studio, ${local(NOW)}`, "Worked"],
    [
      "failed",
      { ...once, confirmed: 1, runs: [keyRun({ result: "failed", code: 2 })] },
      `Used once by Claude Code on Studio, ${local(NOW)}`,
      "Failed, code 2",
    ],
    [
      "lost its end",
      { ...once, confirmed: 1, runs: [keyRun({ result: "unknown", at: NOW - 200 })] },
      `Used once by Claude Code on Studio, ${local(NOW)}`,
      "Result unknown",
    ],
    [
      "did not run",
      { ...once, did_not_run: 1, runs: [keyRun({ result: "did_not_run", launched: false })] },
      `Not used by Claude Code on Studio, ${local(NOW)}`,
      "Did not run",
    ],
    ["was not started yet", { state: "sent", given: NOW }, `Given to Claude Code on Studio, ${local(NOW)}`, "Not started yet"],
  ])("that %s", (_name, change, heading, label) => {
    expect(above(signedRequest(), change)).toBe(heading);
    expect(face(signedRequest(), change).command).toBe(label);
    expect(word(signedRequest(), change)).toBe(label);
  });

  it("without any report says at once that it may have been used, in the list as well", () => {
    const start = { ...once, runs: [keyRun({ result: "unknown", launched: false, reported: 0 })] };
    expect(above(signedRequest(), start)).toBe(`May have been used by Claude Code on Studio, ${local(NOW)}`);
    expect(face(signedRequest(), start)).toMatchObject({ kept: "one", command: "Waiting" });
    expect(word(signedRequest(), start)).toBe("May have been used");
  });

  it("follows what was chosen, not what was asked", () => {
    expect(face(timed, { ...once, confirmed: 1, runs: [keyRun()] })).toMatchObject({ stage: "worked", below: undefined, log: undefined });
    expect(rowFace(known(timed, { ...once, confirmed: 1, runs: [keyRun()] }), NOW)).toMatchObject({ icon: "command", about: "git push" });
  });
});

describe("a filled page", () => {
  const fill = (run: Parameters<typeof keyRun>[0], counts: Partial<KeyRequestRow>) => ({
    ...once,
    ...counts,
    runs: [keyRun({ argv: [], ...run })],
  });

  it("says filled, never signed in", () => {
    const filled = fill({ submitted: true }, { confirmed: 1 });
    expect([above(signIn(), filled), by(signIn(), filled)]).toEqual(["Filled at", `For Claude Code on Studio, ${local(NOW)}`]);
    expect(face(signIn(), filled)).toMatchObject({
      title: { text: "github.com" },
      below: "Username and password · Submitted",
      kept: "page",
      command: undefined,
    });
    expect(rowFace(known(signIn(), filled), NOW)).toMatchObject({
      icon: "site",
      about: "Username and password",
      end: `Claude Code on Studio, ${local(NOW)} · Filled · Submitted`,
    });
  });

  it("says that it was another page, and warns of nothing where nothing was written", () => {
    // An older server may still send the address: a page can put into it what was filled in, so it is shown nowhere.
    const other = fill({ result: "did_not_run", launched: false, reason: "wrong_site", page: "https://gitnub.com" }, { did_not_run: 1 });
    expect([above(signIn(), other), by(signIn(), other)]).toEqual(["Not filled at", `For Claude Code on Studio, ${local(NOW)}`]);
    expect(face(signIn(), other)).toMatchObject({ reason: "The page had another address.", below: undefined, kept: undefined });
    expect(JSON.stringify([face(signIn(), other), face(signIn({ duration: 900 }), { ...given, ...other, state: "live" })])).not.toContain(
      "gitnub",
    );
    const missing = fill({ result: "did_not_run", launched: false, reason: "field_missing" }, { did_not_run: 1 });
    expect(face(signIn(), missing)).toMatchObject({ reason: "The page had no such field." });
  });

  it("says afterwards that the browser kept it after all", () => {
    const filled = fill({ reason: "browser_kept" }, { confirmed: 1 });
    const says = "This browser keeps what is filled in.";
    expect(face(signIn(), filled)).toMatchObject({ stage: "filled", reason: says });
    const { log } = face(signIn({ duration: 900 }), { ...filled, ...given });
    expect(log?.items[0]?.about).toBe(`${local(NOW)} · Filled · Not known if submitted · ${says}`);
  });

  it("counts a part as a use, and no answer as maybe", () => {
    const partly = fill({ result: "failed", code: 1, reason: "page_changed" }, { confirmed: 1 });
    expect(above(signIn(), partly)).toBe("Partly filled at");
    expect(face(signIn(), partly)).toMatchObject({ kept: "many", reason: "The page changed at that moment." });
    expect(above(signIn(), { ...once, unknown: 1 })).toBe("May have been used at");
  });

  it("says whether the form was submitted, only where the agent asked for it", () => {
    const run = (submitted: boolean) => ({ ...once, confirmed: 1, runs: [keyRun({ argv: [], submitted })] });
    const say = (request: SignedRequest, change: Partial<KeyRequestRow>) => [face(request, change).below, word(request, change)];
    expect(say(signIn(), run(true))).toEqual(["Username and password · Submitted", "Filled · Submitted"]);
    expect(say(signIn(), run(false))).toEqual(["Username and password · Not known if submitted", "Filled · Not known if submitted"]);
    for (const [request, change] of [
      [signIn({ submit: "" }), run(true)],
      [signIn({ submit: "" }), run(false)],
    ] as const)
      expect(say(request, change)).toEqual(["Username and password", "Filled"]);
    const again = { ...given, confirmed: 1, runs: run(false).runs };
    expect(face(signIn({ duration: 900 }), again).log?.items[0]?.about).toBe(`${local(NOW)} · Filled · Not known if submitted`);
  });

  it("of a passkey repeats only what the person said", () => {
    const passkey = signIn({ submit: "", fields: [{ name: "", kind: "passkey", label: "Passkey" }] });
    const done = { state: "closed", result: "done", closed: NOW };
    expect([above(passkey, done), by(passkey, done)]).toEqual(["You said you signed in at", `For Claude Code on Studio, ${local(NOW)}`]);
    expect(face(passkey, done)).toMatchObject({ below: "Passkey · Nothing was filled", kept: "page", reason: undefined });
    expect(word(passkey, done)).toBe("Signed in yourself");
    expect(face(passkey, { state: "closed", result: "refused", closed: NOW })).toMatchObject({
      below: "Nothing was filled",
      kept: undefined,
    });
  });

  it("for a time lists each filling", () => {
    const runs = [
      keyRun({ argv: [], submitted: true }),
      keyRun({ attempt: 2, argv: [], result: "did_not_run", launched: false, reason: "wrong_site", page: "https://gitnub.com" }),
    ];
    const seen = face(signIn({ duration: 900 }), { ...given, confirmed: 1, did_not_run: 1, runs });
    expect(seen.log?.items.map((i) => `${i.what}: ${i.about}`)).toEqual([
      `Fill in: ${local(NOW)} · Not filled · The page had another address.`,
      `Fill in: ${local(NOW)} · Filled · Submitted`,
    ]);
    expect(seen).toMatchObject({ clock: { small: `for this page, until ${local(given.until)}` }, kept: "page" });
  });
});

describe("a computer whose words were not compared here", () => {
  const veiled = (change: Partial<KeyRequestRow>, veil: "compare" | "removed" = "compare"): KnownRow => ({
    row: keyRow(timed, change),
    computer: "Studio",
    veil,
  });
  const SECRET = /GITHUB_TOKEN|git|push|release|Claude/;

  it.each<[string, Partial<KeyRequestRow>, object]>([
    ["a request that waits", {}, { above: "Request from", title: "Studio", refuse: true, stop: false }],
    ["one in use", given, { above: "A key is in use on", below: "15 minutes left", refuse: false, stop: true }],
    ["an old one", over, { above: "Request from", below: "Time over", refuse: false, stop: false }],
  ])("%s shows only the computer, the time and the state", (_name, change, want) => {
    expect(veiledFace(veiled(change), NOW)).toMatchObject(want);
    for (const use of [false, true])
      expect(JSON.stringify([veiledFace(veiled(change), NOW), rowFace(veiled(change), NOW, use)])).not.toMatch(SECRET);
  });

  it("a removed one offers nothing any more, not even Compare or Stop, and keeps the warning", () => {
    const gone = veiled({ ...given, unknown: 1 }, "removed");
    expect(veiledFace(gone, NOW)).toMatchObject({ removed: true, refuse: false, stop: false, kept: "one" });
    expect(rowFace(gone, NOW)).toMatchObject({ about: "Removed", stop: false, hot: false });
    expect(inUseRows([gone])).toEqual([]);
    expect(veiledFace(veiled({}, "removed"), NOW).refuse).toBe(false);
  });
});

it("lists what waits first, and what can be stopped before what only still runs", () => {
  const row = (id: string, request: SignedRequest, change: Partial<KeyRequestRow>) => known(request, { id, ...change });
  const old = row("old", timed, { ...over, asked: NOW - 50 });
  const waits = row("waits", signedRequest(), { asked: NOW - 90 });
  const runs = row("runs", signedRequest(), {
    ...once,
    given: NOW + 5,
    asked: NOW + 5,
    confirmed: 1,
    runs: [keyRun({ result: "running" })],
  });
  const live = row("live", timed, given);
  expect(requestRows([old, live, waits, runs]).map((k) => k.row.id)).toEqual(["waits", "runs", "live", "old"]);
  expect(inUseRows([old, runs, waits, live]).map((k) => k.row.id)).toEqual(["live", "runs"]);
});

it("shows the whole address of a page in a list, and only the first line of a script", () => {
  const strange = signIn({ site: "https://github.com.login.evil.com" });
  expect(rowFace(known(strange, {}), NOW)).toMatchObject({
    title: { text: "evil.com" },
    about: "github.com.login.evil.com · Username and password",
    hot: true,
  });
  expect(rowFace(known(signedRequest({ argv: ["sh", "-c", "a\nb"], program: "/usr/bin/sh" }), {}), NOW).about).toBe("sh -c 'a …");
  expect(rowFace(known(timed, given), NOW, true)).toMatchObject({
    about: "Any command by Claude Code on Studio",
    end: "15 min left",
    share: 1,
    stopLabel: "Stop uses of GITHUB_TOKEN",
  });
});

it("uses the same end after a delayed answer and in history", () => {
  const change = { ...given, given: NOW + 480 };
  const clock = local(given.until);
  for (const request of [timed, { ...signIn(), duration: 900 as const }]) {
    const active = face(request, change, NOW + 480);
    expect(active.clock?.big).toBe("7 minutes left");
    expect.soft(active.clock?.small).toContain(`until ${clock}`);
    const stopped = { ...change, state: "closed", result: "stopped", closed: NOW + 600 };
    expect.soft(face(request, stopped, NOW + 960).below).toContain(`until ${local(stopped.closed)}`);
    const ended = { ...over, given: change.given };
    expect.soft(face(request, ended, NOW + 960).below).toContain(`until ${clock}`);
    expect.soft(rowFace(known(request, ended), NOW + 960).end).toContain(`until ${clock}`);
  }
});
