import { describe, expect, it } from "vitest";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import {
  ownLink,
  newCopySync,
  personCopies,
  personCopy,
  sendVia,
  shareRows,
  shareVersions,
  viaChoice,
  type ShareSource,
} from "./destinations.ts";
import { copyStateLabel } from "./wording.ts";

const home: ShareSource = { name: "Home", url: "http://192.168.100.102:7380", mode: "local" };
const hosted: ShareSource = { name: "Home", url: "https://cadenza.mutex.solutions", mode: "public" };

const host = (x: Partial<ShareHost> = {}): ShareHost => ({
  id: "h1",
  name: "Mutex",
  url: "https://cadenza.mutex.solutions",
  agents_may_publish: false,
  publishes: true,
  copies: [],
  created_at: 0,
  ...x,
});
const acme = host({ id: "h2", name: "Acme", url: "https://cadenza.acme.com" });
const copy = (x: Partial<SentCopy> = {}): SentCopy => ({
  id: "sc1",
  artifact_id: "t_1",
  title: "Plan",
  audience: "public",
  host_id: "h1",
  host: "Mutex",
  link: "https://cadenza.mutex.solutions/p/abc",
  version: 2,
  behind: 0,
  sync: "manual",
  state: "public",
  created_at: 0,
  updated_at: 0,
  ...x,
});
const post = (seq: number, template?: string) => ({ seq, attachments: [{ index: 0, template }] });

const titles = (here: ShareSource, hosts: ShareHost[] = [], copies: SentCopy[] = []) =>
  shareRows(here, hosts, copies).map((r) => {
    const lead = r.kind === "connect" && r.lead ? `${r.lead}: ` : "";
    return `${r.kind}: ${lead}${r.title}${r.address ? ` · ${r.address}` : ""}`;
  });

describe("shareRows", () => {
  it("never offers a Local source itself as a place for a public page", () => {
    const self = host({ id: "h9", name: "Home", url: home.url });
    expect(titles(home, [self])).not.toContain("create: Publish on Home · 192.168.100.102:7380");
  });

  it("recognises this Public source behind a gateway without offering a second link", () => {
    const source = { name: "Public QA", mode: "public", url: "http://10.0.2.2:7380" };
    const local = host({ here: true, url: "http://127.0.0.1:7380" });
    const link = copy({ link: `${local.url}/p/abc` });
    const rows = shareRows(source, [local], [link]);
    expect(rows.filter((r) => r.kind === "create" || r.kind === "link")).toMatchObject([
      { kind: "link", name: "Public QA", address: "127.0.0.1:7380", copy: link },
    ]);
    expect(sendVia(source, [local, acme])).toEqual([
      { value: "", label: "Public QA" },
      { value: "h2", label: "Acme" },
    ]);
    expect(personCopy(link, source, [local]).status).toContain("via Public QA");
  });

  it("starts with the private link on this source, named with its address", () => {
    const [first] = shareRows(home, [], []);
    expect(first).toEqual({
      kind: "private",
      title: "Link on Home",
      address: "192.168.100.102:7380",
      dest: "private",
      start: true,
      line: "Only you can open it, signed in to Home. No copy is made.",
    });
  });
  it("recognises the source under a different browser address", () => {
    const self = host({ url: "http://127.0.0.1:8080", here: true });
    expect(shareRows(home, [self], []).some((r) => r.kind === "create")).toBe(false);
    expect(shareRows(hosted, [self], []).filter((r) => r.kind === "create")).toHaveLength(1);
    expect(sendVia(hosted, [self])).toHaveLength(1);
  });
  it("offers to connect Cadenza Hosted when there is nowhere to publish", () => {
    expect(titles(home)).toEqual([
      "private: Link on Home · 192.168.100.102:7380",
      "connect: Publish: Connect Cadenza Hosted · cadenza.mutex.solutions",
      "connect: Connect another source",
    ]);
    expect(shareRows(home, [], [])[1]?.line).toBe("Home is private. Publish on Cadenza Hosted.");
  });
  it("never offers Cadenza Hosted when the operator turned it off", () => {
    expect(titles({ ...home, hostedOff: true })).toEqual([
      "private: Link on Home · 192.168.100.102:7380",
      "connect: Publish: Connect a source",
    ]);
  });
  it("calls the hosted service Cadenza Hosted whatever the host was named, with its address", () => {
    const rows = shareRows(home, [host(), acme], []);
    expect(rows.map((r) => r.title)).toEqual(["Link on Home", "Publish on Cadenza Hosted", "Publish on Acme", "Connect another source"]);
    expect(rows[1]).toMatchObject({
      kind: "create",
      hostId: "h1",
      address: "cadenza.mutex.solutions",
      line: "A public page goes on Cadenza Hosted (cadenza.mutex.solutions). Anyone with the link can view it without signing in.",
    });
  });
  it("names Cadenza Hosted on Hosted itself, never This server", () => {
    expect(titles(hosted)).toEqual([
      "private: Link on Cadenza Hosted · cadenza.mutex.solutions",
      "create: Publish on Cadenza Hosted · cadenza.mutex.solutions",
      "connect: Connect another source",
    ]);
    expect(shareRows(hosted, [], [])[1]).toMatchObject({ hostId: "" });
    const set = shareRows(hosted, [host({ id: "h9", name: "This server" })], []);
    expect(set[1]).toMatchObject({ kind: "create", hostId: "h9", title: "Publish on Cadenza Hosted" });
    expect(set.filter((r) => r.kind === "create")).toHaveLength(1);
  });
  it("knows Hosted by its host on any port, so it never offers to connect itself", () => {
    const here = { name: "Home", url: "https://cadenza.mutex.solutions:8443", mode: "public" };
    expect(titles(here)).toEqual([
      "private: Link on Cadenza Hosted · cadenza.mutex.solutions:8443",
      "create: Publish on Cadenza Hosted · cadenza.mutex.solutions:8443",
      "connect: Connect another source",
    ]);
    expect(sendVia(here, [])).toEqual([{ value: "", label: "Cadenza Hosted" }]);
  });
  it("names a Public source by its own name for links on itself", () => {
    const here = { name: "Acme", url: "https://cadenza.acme.com", mode: "public" };
    expect(titles(here, [host({ id: "h3", name: "This server", url: "https://cadenza.acme.com/" })])).toEqual([
      "private: Link on Acme · cadenza.acme.com",
      "create: Publish on Acme · cadenza.acme.com",
      "connect: Connect Cadenza Hosted · cadenza.mutex.solutions",
      "connect: Connect another source",
    ]);
  });
  it("shows a link in place of its destination, saying where the copy lives", () => {
    const rows = shareRows(home, [host()], [copy({ behind: 1 }), copy({ id: "old", state: "removed" })]);
    expect(rows.map((r) => r.kind)).toEqual(["private", "link", "connect"]);
    expect(rows[1]).toMatchObject({
      title: "Published on Cadenza Hosted",
      address: "cadenza.mutex.solutions",
      line: "A public page is on Cadenza Hosted (cadenza.mutex.solutions). Anyone with the link can view it without signing in.",
      status: "version 2 · 1 version behind",
      where: "on Cadenza Hosted",
      removeAsk: "Unpublish this from Cadenza Hosted? The link stops working. People who opened it may have saved it.",
    });
  });
  it("says a link is up to date and who sent it, and leaves whether it is kept so to the switch", () => {
    const [, link] = shareRows(home, [host()], [copy({ version: 3, sync: "auto", sent_by: "Claude Code" })]);
    expect(link).toMatchObject({ status: "version 3 · up to date · sent by Claude Code" });
  });
  it("says a link an admin took down is taken down, not up to date", () => {
    const [, link] = shareRows(home, [host()], [copy({ version: 3, sync: "auto", state: "taken_down" })]);
    expect(link).toMatchObject({
      kind: "link",
      status: "version 3 · taken down",
      line: "An admin took this page down after a report, so no one can open it. Open the link to see why and to send a counter-notice.",
    });
  });
  it("says a copy sent to a person was taken down by an admin", () => {
    const sent = copy({ audience: "person", host_id: "", host: "", to: "@bao", version: 3, behind: 1, state: "taken_down" });
    expect(personCopies([sent])).toEqual([sent]);
    expect(personCopy(sent, home, []).status).toBe(
      "Taken down by an admin after a report, so they can't open it · version 3 · 1 version behind",
    );
  });
  it("says a link its source never confirmed is not confirmed, and what to do", () => {
    const [, link] = shareRows(home, [host()], [copy({ version: 3, link: "", state: "unconfirmed" })]);
    expect(link).toMatchObject({
      kind: "link",
      status: "version 3 · not confirmed: try again or remove it",
      line: "Cadenza Hosted didn't respond when this was published, so the page may or may not be there. Try again to finish it, or unpublish it.",
    });
    const sent = copy({ audience: "person", to: "@bao", state: "unconfirmed", link: "" });
    expect(personCopy(sent, home, [host()]).status).toContain("not confirmed: try again or remove it");
    expect(copyStateLabel(sent)).toBe("Not confirmed");
    expect([link, personCopy(sent, home, [host()])]).toMatchObject([{ unconfirmed: true }, { unconfirmed: true }]);
  });
  it("doesn't say to try again where the source is not connected any more", () => {
    const gone = host({ disconnected: true });
    const link = shareRows(home, [gone], [copy({ version: 3, link: "", state: "unconfirmed" })]).find((r) => r.kind === "link");
    expect(link).toMatchObject({
      status: "version 3 · not confirmed · source disconnected",
      line: "Cadenza Hosted didn't respond when this was published, so the page may or may not be there.",
    });
    const sent = copy({ audience: "person", to: "@bao", state: "unconfirmed", link: "" });
    expect(personCopy(sent, home, [gone]).status).toMatch(/^not confirmed · version 2 · source disconnected/);
  });
  it("starts on the first place a public link can be made until one was used on this device", () => {
    const starts = (last?: string) =>
      shareRows(home, [host(), acme], [], last).map((r) =>
        r.kind === "connect" ? "" : `${r.start ? "start" : ""}${r.last ? " last" : ""}`,
      );
    expect(starts()).toEqual(["", "start", "", ""]);
    expect(starts("cadenza.acme.com")).toEqual(["", "", "start last", ""]);
    expect(starts("private")).toEqual(["start last", "", "", ""]);
    // A place that is gone falls back to the first one.
    expect(starts("cadenza.gone.test")).toEqual(["", "start", "", ""]);
  });
  it("starts on the link that exists where one was made last", () => {
    const rows = shareRows(home, [host(), acme], [copy()], "cadenza.mutex.solutions");
    expect(rows[1]).toMatchObject({ kind: "link", dest: "cadenza.mutex.solutions", start: true, last: true });
    expect(rows.filter((r) => r.kind !== "connect" && r.start)).toHaveLength(1);
  });
  it("keeps a link on a source that no longer takes new ones", () => {
    const off = shareRows(home, [host({ publishes: false })], [copy()]);
    expect(off.map((r) => r.kind)).toEqual(["private", "link", "connect"]);
    expect(off[1]).toMatchObject({ title: "Published on Cadenza Hosted" });
    const gone = shareRows(home, [], [copy({ host_id: "hx", host: "Acme", link: "https://cadenza.acme.com/p/x" })]);
    expect(gone[1]).toMatchObject({ kind: "link", title: "Published on Acme", address: "cadenza.acme.com" });
  });
  it("says where to remove a page whose source is gone, unless the page is on this source", () => {
    const elsewhere = shareRows(home, [], [copy({ host_id: "hx", host: undefined, link: "https://cadenza.acme.com/p/x" })]);
    expect(elsewhere[1]).toMatchObject({
      kind: "link",
      removeAsk:
        "cadenza.acme.com is disconnected, so the page is still public. Open its link signed in to cadenza.acme.com, unpublish it there, then remove it here.",
    });
    const onThis = shareRows(hosted, [], [copy({ host_id: "hx", host: undefined })]);
    expect(onThis.find((r) => r.kind === "link")).toMatchObject({
      removeAsk: "Unpublish this from Cadenza Hosted? The link stops working. People who opened it may have saved it.",
    });
    const connected = shareRows(home, [host({ publishes: false })], [copy()]);
    expect(connected[1]).toMatchObject({ removeAsk: expect.stringMatching(/^Unpublish this from Cadenza Hosted\?/) });
  });
  it("puts a link on a source that disconnected this one last, never as up to date, and offers nothing there", () => {
    const dead = host({ id: "h0", disconnected: true });
    const old = copy({ id: "sc0", host_id: "h0", behind: 1, sync: "auto" });
    // The same source connected again: the live one takes new links, the dead one only keeps its copy listed.
    const rows = shareRows(home, [host(), dead], [old]);
    expect(rows.map((r) => r.kind)).toEqual(["private", "create", "link", "connect"]);
    expect(rows[1]).toMatchObject({ hostId: "h1" });
    expect(rows[2]).toMatchObject({
      disconnected: true,
      status: "version 2 · source disconnected",
      removeAsk: expect.stringContaining("so the page is still public"),
    });
    expect(titles(home, [dead])).toEqual([
      "private: Link on Home · 192.168.100.102:7380",
      "connect: Publish: Connect Cadenza Hosted · cadenza.mutex.solutions",
      "connect: Connect another source",
    ]);
    expect(sendVia(home, [host(), dead])).toEqual([{ value: "h1", label: "Cadenza Hosted" }]);
    expect(personCopy(copy({ audience: "person", to: "@bao", state: "sent", host_id: "h0" }), home, [dead])).toMatchObject({
      status: "Sent · version 2 · source disconnected · via Cadenza Hosted",
      disconnected: true,
    });
  });
  it("keeps two accounts on one source apart while both are connected", () => {
    const rows = shareRows(home, [host(), host({ id: "h2" })], [copy()]);
    expect(rows.map((r) => r.kind)).toEqual(["private", "link", "create", "connect"]);
    expect(sendVia(home, [host(), host({ id: "h2" })])).toHaveLength(2);
  });
  it("leaves out a host that doesn't publish and copies sent to people", () => {
    expect(titles(home, [acme, host({ publishes: false })], [copy({ audience: "person", to: "@bao" })])).toEqual([
      "private: Link on Home · 192.168.100.102:7380",
      "create: Publish on Acme · cadenza.acme.com",
      "connect: Connect another source",
    ]);
  });
});

describe("sending to a person", () => {
  it("names each way, this source first", () => {
    expect(sendVia(home, [])).toEqual([{ value: "", label: "Home" }]);
    expect(sendVia({ ...home, mode: "public" }, [host(), acme])).toEqual([
      { value: "", label: "Home" },
      { value: "h1", label: "Cadenza Hosted" },
      { value: "h2", label: "Acme" },
    ]);
    expect(sendVia(hosted, [host({ name: "This server" })])).toEqual([{ value: "", label: "Cadenza Hosted" }]);
  });
  it("leaves a Local source out once another source is connected: it can't send to people", () => {
    expect(sendVia(home, [host(), acme])).toEqual([
      { value: "h1", label: "Cadenza Hosted" },
      { value: "h2", label: "Acme" },
    ]);
    expect(viaChoice(home, [host(), acme], {})).toMatchObject({ hostId: "h1", name: "Cadenza Hosted", pick: true, gone: false });
    expect(viaChoice(home, [host(), acme], { chosen: "h2" })).toMatchObject({ hostId: "h2", name: "Acme", pick: true, gone: false });
    expect(viaChoice(home, [acme], {})).toMatchObject({ hostId: "h2", pick: true, gone: false });
  });
  it("shows no Via for this source alone", () => {
    expect(viaChoice(home, [], {})).toMatchObject({ hostId: "", name: "Home", pick: false, gone: false });
  });
  it("takes no other server for a chosen one that is gone", () => {
    expect(viaChoice(hosted, [acme], { chosen: "h9" })).toMatchObject({ hostId: "h9", pick: true, gone: true });
  });
  it("takes no other server for the one it began on, whatever comes and goes", () => {
    const { first } = viaChoice(home, [host(), acme], {});
    expect(first).toBe("h1");
    expect(viaChoice(home, [acme, host()], { first })).toMatchObject({ hostId: "h1", gone: false });
    expect(viaChoice(home, [acme], { first })).toMatchObject({ hostId: "h1", pick: true, gone: true });
    expect(viaChoice(home, [host({ disconnected: true }), acme], { first })).toMatchObject({ hostId: "h1", gone: true });
    const away = viaChoice(home, [acme], { first });
    expect(viaChoice(home, [host(), acme], away).gone).toBe(true);
    expect(viaChoice(home, [acme], { first, chosen: "h2" })).toMatchObject({ hostId: "h2", gone: false });
    // This server turned Local: the ones it is connected to are not taken for it.
    const own = viaChoice({ ...home, mode: "public" }, [acme], {}).first;
    expect(own).toBe("");
    expect(viaChoice(home, [acme], { first: own })).toMatchObject({ hostId: "", gone: true });
  });
  it("begins on the server connected later when this one had nowhere to send", () => {
    const { first } = viaChoice(home, [], {});
    expect(first).toBeUndefined();
    expect(viaChoice(home, [acme], { first })).toMatchObject({ hostId: "h2", gone: false, first: "h2" });
  });
  it("lists the copies people still have, with their state and the source they went through", () => {
    const sent = copy({ id: "p1", audience: "person", to: "@bao", state: "opened", host_id: "h1", behind: 2 });
    const asked = copy({ id: "p2", audience: "person", to: "bob@acme.dev", state: "pending", host_id: undefined, host: undefined });
    const back = copy({ id: "p3", audience: "person", state: "removed" });
    expect(personCopies([copy(), sent, asked, back]).map((c) => c.id)).toEqual(["p1", "p2"]);
    expect(personCopy(sent, home, [host()])).toEqual({
      title: "@bao",
      status: "Opened · version 2 · 2 versions behind · via Cadenza Hosted",
      where: "sent to @bao",
      removeAsk: "Take the copy back from @bao? They may have seen it already.",
    });
    expect(personCopy({ ...asked, audience: "link", to: undefined }, home, [])).toMatchObject({
      title: "Copy link",
      status: "version 2",
      removeAsk: "Take back this copy? The link stops working and everyone loses access.",
    });
    expect(personCopy(asked, home, [])).toMatchObject({ title: "bob@acme.dev", status: "Invited · version 2" });
    expect(personCopy({ ...sent, state: "declined" }, home, []).status).toMatch(/^Sent · /);
  });
});

describe("what there is to share", () => {
  it("keeps a new copy in sync only for the latest version", () => {
    expect(newCopySync(true)).toBe(true);
    expect(newCopySync(true, 2, 2)).toBe(true);
    expect(newCopySync(true, 1, 2)).toBe(false);
    expect(newCopySync(false, 2, 2)).toBe(false);
  });
  it("has no version to share while every version is a question", () => {
    expect(shareVersions([post(1, "note"), post(2, "options")])).toEqual({ version: 1, latest: 1 });
  });
  it("shares the version on screen, or the latest work when a question is on screen", () => {
    const posts = [post(1, "report"), post(2, "report"), post(3, "decision")];
    expect(shareVersions(posts, posts[0])).toEqual({ version: 1, latest: 2 });
    expect(shareVersions(posts, posts[2])).toEqual({ version: 2, latest: 2 });
    expect(shareVersions(posts)).toEqual({ version: 2, latest: 2 });
    expect(shareVersions([post(1, "decision")])).toEqual({});
  });
  it("counts the pages of the version it shares, not of the newest one or of the question on screen", () => {
    const paged = (seq: number, n: number) => ({
      seq,
      attachments: [{ index: 0, data: { slots: [], pages: Array.from({ length: n }, (_, i) => ({ id: `p${i}`, title: "", slots: [] })) } }],
    });
    const posts = [paged(1, 2), paged(2, 9), post(3, "decision")];
    expect(shareVersions(posts, posts[0])).toEqual({ version: 1, latest: 2, note: "All 2 pages are shared, including collapsed parts." });
    expect(shareVersions(posts, posts[2])).toEqual({ version: 2, latest: 2, note: "All 9 pages are shared, including collapsed parts." });
  });
});

it("describes the original address without claiming only its owner can open it", () => {
  expect(ownLink(hosted).line).toBe("For people who already have access on Cadenza Hosted.");
});
