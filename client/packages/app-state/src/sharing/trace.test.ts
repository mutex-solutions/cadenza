import { describe, expect, it } from "vitest";
import type { Person, PostView, SentCopy, ShareLink, TraceLine } from "@cadenza/app-transport/api";
import { traceDays, traceWords } from "./trace.ts";

const person = (id: string, name: string, handle = id): Person => ({ id, name, handle, server: "c.test" });
const long = person("long", "Long");
const mai = person("mai", "Mai");
const post = (seq: number, extra: Partial<PostView> = {}) =>
  ({ id: `p_${seq}`, seq, title: "", attachments: [], ...extra }) as unknown as PostView;
const copy = (extra: Partial<SentCopy>) => ({ id: "sc1", audience: "public", ...extra }) as SentCopy;
const line = (action: string, extra: Partial<TraceLine> = {}): TraceLine => ({
  seq: 1,
  at: 0,
  by_kind: "person",
  person: mai,
  action,
  ...extra,
});

function say(l: TraceLine, { copies = [] as SentCopy[], posts = [post(1), post(2)], lines = [l] } = {}) {
  const { who, of, what } = traceWords({ sharing: { owner: long, copies }, posts, lines })(l);
  return `${who}${of ? `, ${of},` : ""} ${what}`;
}

describe("the words of the trace", () => {
  it.each<[string, TraceLine]>([
    ["Codex, agent of Mai, opened it", line("opened", { by_kind: "agent", agent: "codex" })],
    [
      "Codex, your agent, invited Mai by mention · can view",
      line("mention_shared", { by_kind: "agent", agent: "codex", person: long, about: mai, role_to: "view" }),
    ],
    ["Your agent mentioned someone without sharing", line("mention_dropped", { by_kind: "agent", person: long })],
    ["You created a link", line("link_made", { person: long })],
    ["You invited Mai · can edit", line("person_invited", { person: long, subject_kind: "person", about: mai, role_to: "edit" })],
    ["You invited someone by email · can view", line("person_invited", { person: long, link_id: "l1", role_to: "view" })],
    ["Mai joined · can edit", line("person_joined", { about: mai, role_to: "edit" })],
    ["Mai joined via a link · can view", line("person_joined", { about: mai, link_id: "l1", role_to: "view" })],
    ["You removed Mai", line("person_removed", { person: long, about: mai, role_from: "edit" })],
    ["You revoked an invitation by email", line("person_removed", { person: long, link_id: "l1", role_from: "edit" })],
    ["You changed what Mai can do · can edit", line("role_changed", { person: long, about: mai, role_from: "view", role_to: "edit" })],
    ["You changed an invitation by email · can view", line("role_changed", { person: long, link_id: "l1", role_to: "view" })],
    ["The server took this artifact down after a report", line("taken_down", { by_kind: "server", person: undefined })],
    ["The server took a link down after a report", line("taken_down", { by_kind: "server", person: undefined, subject_kind: "link" })],
    ["Mai left", line("person_left", { about: mai })],
    ["Mai changed the text · version 2", line("version", { version: 2 })],
    ["You added version 1", line("version", { person: long, version: 1 })],
    ["Mai answered question 2 · version 1", line("answered", { question: 2, version: 1 })],
    ["Mai approved version 2", line("approved", { version: 2 })],
    ["Mai approved it", line("approved")],
    ["The server deleted it", line("deleted", { by_kind: "server", person: undefined })],
  ])("%s", (want, l) => expect(say(l)).toBe(want));

  it("counts versions as the tabs do, without the posts that only ask", () => {
    const posts = [post(1), post(2, { question_only: true }), post(3)];
    expect(say(line("version", { version: 3 }), { posts })).toBe("Mai changed the text · version 2");
    expect(say(line("commented", { version: 9 }), { posts })).toBe("Mai commented");
  });

  it("always says whose an agent is, whatever it calls itself", () => {
    const by = (agent: string | undefined, p: Person) => say(line("version", { by_kind: "agent", person: p, agent, version: 2 }));
    expect(by("codex", long)).toBe("Codex, your agent, added version 2");
    expect(by("You", mai)).toBe("You, agent of Mai, added version 2");
    expect(by(undefined, long)).toBe("Your agent added version 2");
    expect(by("", mai)).toBe("Mai's agent added version 2");
  });

  it("tells people of one name apart, and somebody who took the name You from you", () => {
    const other = line("commented", { person: person("m2", "mai", "mai_2") });
    const lines = [line("commented"), other];
    expect(lines.map((l) => say(l, { lines }))).toEqual(["Mai (@mai) commented", "mai (@mai_2) commented"]);
    expect(say(line("commented", { person: person("x", "You", "eve") }))).toBe("You (@eve) commented");
    expect(say(line("commented", { person: person("x", "", "eve") }))).toBe("@eve commented");
    expect(say(line("commented", { person: undefined }))).toBe("Someone commented");
  });

  it("puts the handle beside every name that could be taken for you, your agent or the server", () => {
    const by = (name: string) => say(line("commented", { person: person("x", name, "eve") }));
    const names = ["Your agent", "Someone", "the server", "Keep up to date", "Mai's agent", "Codex, your agent"];
    const alike = ["Yоu", "Ｙｏｕ", "You\u200b", "The\u00a0server", "Your  agent\u2060", "Long (@long)"];
    for (const name of [...names, ...alike]) expect(by(name)).toBe(`${name} (@eve) commented`);
    expect(by("Eve")).toBe("Eve commented");
    expect(say(line("commented", { person: person("x", "You", "") }))).toBe("Someone commented");
  });

  it("names the page or copy while it is there, and never an email address", () => {
    const about = (action: string, by_kind = "person") =>
      line(action, { by_kind, person: by_kind === "server" ? undefined : long, subject_kind: "copy", subject_id: "sc1", version: 2 });
    const page = [copy({ name: "For the team" })];
    const at = [copy({ audience: "person", to: "@thu" })];
    const mail = [copy({ audience: "person", to: "thu@acme.dev" })];
    expect(say(about("page_made"), { copies: page })).toBe("You published version 2 as “For the team”");
    // Lines from before the trace said how, and several changes together.
    expect(say(about("page_changed"), { copies: page })).toBe("You changed the settings for the public page “For the team”");
    expect(say(about("copy_changed"), { copies: mail })).toBe("You changed the copy settings");
    expect(say(about("page_removed"))).toBe("You unpublished the public page");
    expect(say(about("copy_sent"), { copies: at })).toBe("You sent a copy of version 2 to @thu");
    expect(say(about("copy_sent"), { copies: mail })).toBe("You sent a copy of version 2");
    expect(say(about("page_updated", "server"))).toBe("Keep up to date updated the public page · version 2");
    expect(say(about("sync_off", "server"), { copies: page })).toBe("Keep up to date stopped on the public page “For the team”");
    expect(say(about("sync_off", "server"), { copies: at })).toBe("Keep up to date stopped on the copy sent to @thu");
    expect(say(about("taken_down", "server"), { copies: page })).toBe("The server took the public page “For the team” down after a report");
    expect(say(about("takedown_ended", "server"), { copies: mail })).toBe("The server restored the copy after a takedown");
    expect(say(about("sync_off"))).toBe("You turned off Keep up to date for a public page or copy");
  });

  it("says how a page, a copy's link or a link changed", () => {
    const how = (action: string, change: string, name?: string) =>
      say(line(action, { person: long, subject_kind: "copy", subject_id: "sc1", change }), { copies: name ? [copy({ name })] : [] });
    expect(how("page_changed", "off", "V")).toBe("You switched off the public page “V”");
    expect(how("page_changed", "on", "V")).toBe("You switched on the public page “V”");
    expect(how("page_changed", "reset", "V")).toBe("You reset the link of the public page “V”");
    expect(how("page_changed", "renamed", "V")).toBe("You renamed the public page “V”");
    expect(how("page_changed", "ends")).toBe("You changed when the public page ends");
    expect(how("copy_changed", "off", "V")).toBe("You switched off the link of a copy “V”");
    expect(how("copy_changed", "reset")).toBe("You reset the link of a copy");
    expect(how("page_changed", "painted", "V")).toBe("You changed the settings for the public page “V”");
    expect(how("page_changed", "constructor", "V")).toBe("You changed the settings for the public page “V”");
    const link = (change?: string) =>
      traceWords({ sharing: { owner: long, copies: [], links: [{ id: "l1", name: "V" } as ShareLink] }, posts: [], lines: [] })(
        line("link_changed", { subject_kind: "link", subject_id: "l1", link_id: "l1", change }),
      ).what;
    expect(["off", "on", "reset", "renamed", "ends", undefined].map(link)).toEqual([
      "switched off link “V”",
      "switched on link “V”",
      "reset link “V”",
      "renamed link “V”",
      "changed when link “V” ends",
      "changed link “V”",
    ]);
  });

  it("says whom you told about a page, and never whose an address is", () => {
    const copies = [copy({ name: "V" })];
    const kx = person("kx", "", "kx");
    const byName = line("page_told", { person: long, subject_kind: "person", subject_id: "kx", about: kx, link_id: "sc1" });
    expect(say(byName, { copies })).toBe("You told @kx about the public page “V”");
    // The server names no account in it.
    const noAccount = { ...byName, subject_id: undefined, about: { ...kx, id: "" } };
    expect(say(noAccount, { copies })).toBe("You told @kx about the public page “V”");
    const onPage = { person: long, subject_kind: "copy", subject_id: "sc1" };
    expect(say(line("page_told", { ...onPage, change: "email" }), { copies })).toBe("You told someone by email about the public page “V”");
    expect(say(line("page_told", onPage))).toBe("You told someone about the public page");
  });

  it("still shows who and when for a word it doesn't know", () => {
    expect(say(line("teleported"))).toBe("Mai did something this app version can't show");
    expect(say(line("constructor"))).toBe("Mai did something this app version can't show");
  });
});

it("puts the lines under their days, this device's days", () => {
  const at = (y: number, m: number, d: number, h: number) => new Date(y, m, d, h).getTime();
  const times = [at(2026, 11, 25, 21), at(2026, 11, 25, 0), at(2026, 11, 24, 23), at(2026, 11, 22, 9), at(2025, 11, 25, 9)];
  const days = traceDays(
    times.map((t, seq) => line("commented", { seq, at: t })),
    at(2026, 11, 25, 22),
  );
  expect(days.map((d) => [d.label, d.lines.length])).toEqual([
    ["Today, 25 December", 2],
    ["Yesterday, 24 December", 1],
    ["Tuesday 22 December", 1],
    ["Thursday 25 December 2025", 1],
  ]);
});

it("names a link when made and accepted", () => {
  const sharing = { owner: long, copies: [], links: [{ id: "l1", name: "Team" } as ShareLink] };
  const say = traceWords({ sharing, posts: [], lines: [] });
  expect(say(line("link_made", { subject_kind: "link", subject_id: "l1" })).what).toBe("created link “Team”");
  expect(say(line("person_joined", { link_id: "l1" })).what).toBe("joined via link “Team”");
});
