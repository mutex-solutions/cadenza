import { ApiError } from "@cadenza/app-transport";
import { describe, expect, it, vi } from "vitest";
import { NameLine } from "../names/nameLine.ts";
import { PeopleList } from "../people/peopleList.ts";
import { readRecipient } from "./recipient.ts";
import {
  copiesNotSentLine,
  copiesSentCount,
  copiesSentLine,
  hasEmails,
  latelyGivenTo,
  limitLine,
  accountFirstLine,
  sendCopies,
  sendLabel,
  tellPeople,
} from "./sendCopies.ts";

interface Send {
  params: { id: string };
  body: { to: string; host_id?: string; version?: number; send_id: string };
}

const lost = () => new ApiError("offline", "The server didn't respond", 0);

/** A server that knows sends by their id, unless features says otherwise; its newest version is `latest`. */
function setup(
  people: string,
  refuse: (to: string) => unknown = () => undefined,
  version: number | null = 2,
  own: () => unknown = () => ({ handle: "" }),
) {
  const list = new PeopleList(readRecipient);
  list.type(people);
  const calls: Send[] = [];
  const answer = { refuse, latest: 1, features: ["send-once"] as string[] | undefined };
  const call = vi.fn(async (name: string, opts: Send) => {
    if (name === "people" || name === "share-host-handle") return own();
    if (name === "version") {
      if (!answer.features) throw lost();
      return { features: answer.features };
    }
    calls.push(opts);
    const e = answer.refuse(opts.body.to);
    if (e) throw e;
    return { version: opts.body.version ?? answer.latest };
  });
  const line = new NameLine({ call } as never);
  const send = (hostId = "", chosen = "") => {
    // As the dialog does when a source is chosen.
    if (hostId) void line.load(hostId);
    return sendCopies({ call } as never, list, { id: "t_1", hostId, chosen, version: version ?? undefined, line });
  };
  const to = () => calls.splice(0).map((c) => c.body.to);
  return { list, calls, call, send, to, answer, line };
}

it("checks Via after preparing the copy and before each recipient", async () => {
  const s = setup("@mai, @bao, @chi");
  let connected = true;
  const way = { id: "t_1", hostId: "", line: s.line, current: () => connected };
  const first = async () => {
    connected = false;
  };
  await sendCopies({ call: s.call } as never, s.list, { ...way, first });
  expect(s.to()).toEqual([]);
  connected = true;
  s.answer.refuse = (to) => {
    if (to === "@bao") connected = false;
  };
  expect(await sendCopies({ call: s.call } as never, s.list, way)).toEqual({ sent: ["@mai", "@bao"], failed: ["@chi"] });
  expect(s.to()).toEqual(["@mai", "@bao"]);
  await s.send();
  expect(s.to()).toEqual(["@chi"]);
});

it("sends one call for each, also for what is still typed, each under an id of its own", async () => {
  const s = setup("mai@example.com, @bao, mai@");
  s.list.type("chi");
  const result = await s.send("h1");
  expect(s.calls.map((c) => [c.params.id, c.body.to, c.body.host_id, c.body.version])).toEqual([
    ["t_1", "mai@example.com", "h1", 2],
    ["t_1", "@bao", "h1", 2],
    ["t_1", "@chi", "h1", 2],
  ]);
  const ids = s.calls.map((c) => c.body.send_id);
  expect(new Set(ids).size).toBe(3);
  for (const id of ids) expect(id).toMatch(/^[A-Za-z0-9_-]{8,64}$/);
  expect(result).toEqual({ sent: ["mai@example.com", "@bao", "@chi"], failed: [] });
  // What is no address was never sent and waits to be corrected.
  expect(s.list.getState().boxes.map((b) => b.name)).toEqual(["mai@"]);
});

it("keeps who was refused with the reason, and the next press sends only to them", async () => {
  const s = setup(
    "@mai, @bao, @chi",
    (to) => to === "@bao" && new ApiError("conflict", "@bao already has a copy of this", 409, "remove it first"),
  );
  expect(await s.send()).toEqual({ sent: ["@mai", "@chi"], failed: ["@bao"] });
  expect(s.list.getState()).toMatchObject({
    busy: false,
    boxes: [{ name: "@bao", failed: "@bao already has a copy of this. Remove it first." }],
  });
  s.to();
  s.answer.refuse = () => undefined;
  await s.send();
  expect(s.to()).toEqual(["@bao"]);
  expect(s.list.getState().boxes).toEqual([]);
});

it("asks again under the same id when the answer was lost, and stops there: nobody after it was tried", async () => {
  const s = setup("@mai, @bao, @chi", (to) => to === "@bao" && new ApiError("offline", "The server didn't respond", 0));
  expect(await s.send()).toEqual({ sent: ["@mai"], failed: ["@bao", "@chi"], lost: ["@bao"] });
  const first = s.calls.splice(0);
  expect(first.map((c) => c.body.to)).toEqual(["@mai", "@bao"]);
  const [bao, chi] = s.list.getState().boxes;
  expect([bao?.failed, chi?.failed]).toEqual([
    "The server didn't respond, so it may have arrived. Press Send again: no one gets it twice.",
    undefined,
  ]);
  s.answer.refuse = () => undefined;
  await s.send();
  expect(s.calls.map((c) => c.body.to)).toEqual(["@bao", "@chi"]);
  expect(s.calls[0]!.body.send_id).toBe(first[1]!.body.send_id);
});

it("doesn't say that a copy may have arrived when it never left the device", async () => {
  const away = new ApiError("offline", "No connection to the server. Nothing was sent.", 0, undefined, undefined, { neverSent: true });
  const s = setup("@bao", () => away);
  expect(await s.send()).toEqual({ sent: [], failed: ["@bao"] });
  expect(s.list.getState().boxes[0]?.failed).toBe(away.message);
});

it.each([
  ["signed out", new ApiError("unauthorized", "sign in", 401)],
  ["asked too often", new ApiError("rate_limited", "too many", 429)],
  ["the other server away", new ApiError("unavailable", "Team did not answer", 503)],
])("stops at the first when nobody would get through: %s", async (_, error) => {
  const s = setup("@mai, @bao", () => error);
  expect((await s.send())?.failed).toEqual(["@mai", "@bao"]);
  expect(s.to()).toEqual(["@mai"]);
});

it("goes on with the emails when no more can go to @names for now", async () => {
  const tooOften = new ApiError("rate_limited", "too many tries", 429, undefined, undefined, { reason: "nobody_too_often" });
  const s = setup("@mai, mai@example.com, @bao, bao@example.com", (to) => to.startsWith("@") && tooOften);
  expect(await s.send()).toEqual({ sent: ["mai@example.com", "bao@example.com"], failed: ["@mai", "@bao"] });
  // The other @name isn't asked for: each try would only be refused.
  expect(s.to()).toEqual(["@mai", "mai@example.com", "bao@example.com"]);
  expect(s.list.getState().boxes.map((b) => b.failed)).toEqual(["Too many tries.", "Too many tries."]);
});

describe("one version for everybody", () => {
  const versions = (calls: Send[]) => calls.map((c) => [c.body.to, c.body.version]);

  it("gives everybody the version the first one got, also at the next press, while newer ones are made", async () => {
    const s = setup("@mai, @bao, @chi", (to) => to === "@bao" && new ApiError("forbidden", "no", 403), null);
    await s.send();
    s.answer.latest = 2;
    s.answer.refuse = () => undefined;
    s.list.type("@dan");
    await s.send();
    expect(versions(s.calls)).toEqual([
      ["@mai", undefined],
      ["@bao", 1],
      ["@chi", 1],
      ["@bao", 1],
      ["@dan", 1],
    ]);
  });

  it("asks first for the one whose answer was lost: that copy may have the version", async () => {
    const s = setup("@mai, @bao", (to) => (to === "@mai" ? new ApiError("forbidden", "no", 403) : lost()), null);
    await s.send();
    s.answer.refuse = () => undefined;
    s.calls.length = 0;
    await s.send();
    expect(versions(s.calls)).toEqual([
      ["@bao", undefined],
      ["@mai", 1],
    ]);
  });

  it("takes the newest for the next Send, once everybody has theirs or the field was emptied", async () => {
    const s = setup("@mai", undefined, null);
    await s.send();
    s.answer.latest = 2;
    s.list.type("@bao, @chi");
    s.answer.refuse = (to) => to === "@chi" && new ApiError("forbidden", "no", 403);
    await s.send();
    s.list.remove(s.list.getState().boxes[0]!.id);
    s.list.type("@dan");
    await s.send();
    expect(versions(s.calls)).toEqual([
      ["@mai", undefined],
      ["@bao", undefined],
      ["@chi", 2],
      ["@dan", undefined],
    ]);
  });

  it("keeps the version chosen when another one is on screen at the next press", async () => {
    const s = setup("@mai", () => new ApiError("forbidden", "no", 403));
    await s.send();
    s.answer.refuse = () => undefined;
    await sendCopies({ call: s.call } as never, s.list, { id: "t_1", hostId: "", version: 3, line: s.line });
    expect(versions(s.calls)).toEqual([
      ["@mai", 2],
      ["@mai", 2],
    ]);
  });
});

describe("on a server that doesn't know a send by its id", () => {
  const LOOK = "This may have gone out. Look at the copies first. To send it again, remove the name and add it.";

  it("doesn't send again to somebody who may have it, until they are added again", async () => {
    const s = setup("@mai, @bao", (to) => to === "@mai" && lost());
    s.answer.features = [];
    const result = await s.send();
    expect(result).toEqual({ sent: [], failed: ["@mai", "@bao"], unsure: ["@mai"] });
    expect(s.list.getState().boxes[0]).toMatchObject({ name: "@mai", failed: LOOK });
    expect(copiesNotSentLine(result!)).toBe("Not sent to @bao. It may have reached @mai: look at the copies first.");
    s.answer.refuse = () => undefined;
    s.to();
    expect(await s.send()).toEqual({ sent: ["@bao"], failed: [] });
    expect(await s.send()).toBeUndefined();
    expect(s.to()).toEqual(["@bao"]);
    s.list.remove(s.list.getState().boxes[0]!.id);
    s.list.type("@mai");
    await s.send();
    expect(s.to()).toEqual(["@mai"]);
  });

  it("finds out before it asks again when the server couldn't say", async () => {
    const s = setup("@mai, @bao", (to) => to === "@mai" && lost());
    s.answer.features = undefined;
    await s.send();
    s.to();
    // Still away: nothing is sent, and the same words stay.
    expect(await s.send()).toEqual({ sent: [], failed: ["@mai", "@bao"], lost: ["@mai"] });
    expect(s.list.getState().boxes[0]?.failed).toBe(
      "The server didn't respond, so it may have arrived. Press Send again: no one gets it twice.",
    );
    expect(s.to()).toEqual([]);
    s.answer.features = [];
    expect(await s.send()).toEqual({ sent: ["@bao"], failed: ["@mai"], unsure: ["@mai"] });
    expect(s.to()).toEqual(["@bao"]);
    expect(s.list.getState().boxes[0]?.failed).toBe(LOOK);
  });

  it("asks a server that was replaced by an older one meanwhile", async () => {
    const s = setup("@mai", lost);
    await s.send();
    s.answer.features = [];
    await s.send();
    expect(s.to()).toEqual(["@mai"]);
  });

  it("holds back a copy the server it goes through didn't confirm", async () => {
    const s = setup("@mai", () => new ApiError("unavailable", "Team did not answer", 503));
    s.answer.features = [];
    expect((await s.send("h1"))?.unsure).toEqual(["@mai"]);
    expect(await s.send("h1")).toBeUndefined();
    expect(s.to()).toEqual(["@mai"]);
  });
});

describe("when the source they were sent through is gone", () => {
  const through = (calls: Send[]) => calls.splice(0).map((c) => [c.body.to, c.body.host_id]);

  it("asks no other source for a copy that may have gone out, until the name is added again", async () => {
    const s = setup("@mai", lost);
    await s.send("h1");
    s.answer.refuse = () => undefined;
    s.calls.length = 0;
    // Also when the other one is picked by hand: this one may have arrived.
    expect(await s.send("h2", "h2")).toEqual({ sent: [], failed: ["@mai"], unsure: ["@mai"] });
    expect(await s.send("h2")).toBeUndefined();
    expect(s.calls).toEqual([]);
    expect(s.list.getState().boxes[0]?.failed).toMatch(/^This may have gone out through another source\. Look at the copies first\./);
    s.list.remove(s.list.getState().boxes[0]!.id);
    s.list.type("@mai");
    await s.send("h2");
    expect(through(s.calls)).toEqual([["@mai", "h2"]]);
  });

  it("holds who was refused or not reached there too, unless the other source is picked by hand", async () => {
    const refuse = (to: string) =>
      to === "@mai" ? new ApiError("not_found", "nobody is @mai", 404) : new ApiError("unauthorized", "no", 401);
    const s = setup("@mai, @bao, @chi", refuse);
    await s.send("h1");
    s.answer.refuse = () => undefined;
    s.calls.length = 0;
    s.list.type("@dan");
    expect(await s.send("h2", "h1")).toEqual({ sent: ["@dan"], failed: ["@mai", "@bao", "@chi"] });
    expect(through(s.calls)).toEqual([["@dan", "h2"]]);
    expect(s.list.getState().boxes[2]?.failed).toMatch(/^This was meant for another source\./);

    const again = setup("@mai, @bao, @chi", refuse);
    await again.send("h1");
    again.answer.refuse = () => undefined;
    again.calls.length = 0;
    await again.send("h2", "h2");
    expect(through(again.calls)).toEqual([
      ["@mai", "h2"],
      ["@bao", "h2"],
      ["@chi", "h2"],
    ]);
  });
});

it("starts a new send for somebody who was not found", async () => {
  const s = setup("@bao", () => new ApiError("not_found", "nobody is @bao", 404));
  await s.send();
  await s.send();
  expect(s.calls[0]!.body.send_id).not.toBe(s.calls[1]!.body.send_id);
});

it("sends nothing twice when pressed twice, and nothing when nobody is ready", async () => {
  const s = setup("@mai, @bao");
  const [first, second] = await Promise.all([s.send(), s.send()]);
  expect([first?.sent, second]).toEqual([["@mai", "@bao"], undefined]);
  expect(s.to()).toEqual(["@mai", "@bao"]);
  s.list.type("mai@");
  expect(await s.send()).toBeUndefined();
  expect(s.list.getState().boxes[0]?.wrong).toMatch(/@name/);
  expect(s.to()).toEqual([]);
});

it("says how it went", () => {
  expect(["", "@mai"].map((n) => copiesSentLine({ sent: n ? [n] : [], failed: [] }))).toEqual(["", "Sent to @mai"]);
  expect(copiesSentLine({ sent: ["@mai", "@bao"], failed: [] })).toBe("Sent to 2 people");
  expect(copiesNotSentLine({ sent: ["@mai"], failed: [] })).toBe("");
  expect(copiesNotSentLine({ sent: [], failed: ["@bao"] })).toBe("Not sent to @bao.");
  expect(copiesNotSentLine({ sent: ["@mai", "@chi"], failed: ["@bao", "@lan"] })).toBe("Not sent to 2 people.");
  expect(copiesNotSentLine({ sent: [], failed: ["@bao", "@lan"] }, true)).toBe("Not sent to @bao, @lan. Open Share to try again.");
  expect(copiesNotSentLine({ sent: [], failed: ["@a1", "@b1", "@c1", "@d1"] }, true)).toBe(
    "Not sent to 4 people. Open Share to try again.",
  );
  expect(copiesNotSentLine({ sent: ["@chi"], failed: ["@bao", "@lan"], unsure: ["@bao"] }, true)).toBe(
    "Not sent to @lan. Open Share to try again. It may have reached @bao. Open Share and look at the copies first.",
  );
  expect([0, 1, 5].map(sendLabel)).toEqual(["Send", "Send", "Send to 5"]);
});

it("says before sending when the list is over what is left, without saying who has an account", () => {
  const { list } = setup("a@x.com, b@x.com, @bao");
  list.type("c@x.com");
  expect(limitLine(list, "", { copies: 4, invites: 3 })).toBe("");
  expect(limitLine(list, "", { copies: 3, invites: 9 })).toBe("You can send 3 more this hour. The rest stay here.");
  expect(limitLine(list, "", { copies: 0, invites: 9 })).toBe("Hourly limit reached. Try again later.");
  expect(limitLine(list, "", { copies: 9, invites: 2 })).toBe("2 email invitations left today. Use @names for the rest.");
  expect(limitLine(list, "", { copies: 9, invites: 0 })).toBe("No email invitations left today. Use @names for the rest.");
  expect(limitLine(new PeopleList(readRecipient), "", { copies: 0, invites: 0 })).toBe("");
});

it("says that new people need an account first, for every email address alike, and what the reader can do about it", () => {
  const closed = { accountFirst: true };
  for (const to of ["a@x.com", "somebody-with-an-account@x.com", "@bao, a@x.com"]) {
    const { list } = setup(to);
    expect(accountFirstLine(list, "", { ...closed, admin: true })).toBe(
      "New people need an account here first. Invite them under Admin → Users.",
    );
    // A member has no Admin.
    expect(accountFirstLine(list, "", closed)).toBe("New people need an account here first. Ask an admin to invite them.");
  }
  const { list } = setup("a@x.com, b@x.com");
  expect(accountFirstLine(list, "", { accountFirst: false })).toBe("");
  // Another server has its own rule, and who has an @name has an account.
  expect(accountFirstLine(list, "h1", closed)).toBe("");
  expect(accountFirstLine(setup("@bao").list, "", closed)).toBe("");
});

it("does not guess limits for another server or one that does not say", () => {
  const { list } = setup(Array.from({ length: 21 }, (_, i) => `p${i}@x.com`).join(", "));
  expect(limitLine(list, "", { copies: 60, invites: 20 })).toBe("20 email invitations left today. Use @names for the rest.");
  expect(limitLine(list, "h1", { copies: 1, invites: 1 })).toBe("");
  expect(limitLine(list, "", undefined)).toBe("");
});

it("counts the addresses of the next press, also when several are still typed", () => {
  const { list } = setup(Array.from({ length: 62 }, (_, i) => `p${i}@x.com`).join(", "));
  for (const b of list.ready()) list.done(b.id);
  expect(limitLine(list, "", { copies: 5, invites: 1 })).toBe("1 email invitation left today. Use @names for the rest.");
  expect(limitLine(list, "", { copies: 5, invites: 2 })).toBe("");
});

const kept = (name: string) => ({ handle: "", people_field: "known", suggested: name, suggested_from: "email" });
const refusal = (reason: string, ...free: string[]) => new ApiError("conflict", "x", 409, undefined, undefined, { reason, free });

it("sends the name the line shows with every copy", async () => {
  const s = setup("@mai, @bao", undefined, 2, () => kept("long.dinh"));
  await s.line.load();
  expect(await s.send()).toEqual({ sent: ["@mai", "@bao"], failed: [] });
  expect(s.calls.map((c) => (c.body as { as?: string }).as)).toEqual(["long.dinh", "long.dinh"]);
  expect(s.line.getState().name).toBe("");
});

it.each(["handle_not_free", "handle_changed"])("stops at %s, marks nobody for it, and the next press sends to them all", async (reason) => {
  const s = setup(
    "@mai, @bao",
    () => refusal(reason, "long.47"),
    2,
    () => kept("long.dinh"),
  );
  await s.line.load();
  const done = await s.send();
  expect(done).toEqual({ sent: [], failed: ["@mai", "@bao"], named: true });
  // The line above Send says why; somebody who closed Share meanwhile reads it here.
  expect(copiesNotSentLine(done!)).toBe("");
  expect(copiesNotSentLine(done!, true)).toBe("Not sent to @mai, @bao. Open Share to try again.");
  expect(s.to()).toEqual(["@mai"]);
  expect(s.list.getState().boxes.map((b) => [b.name, b.failed])).toEqual([
    ["@mai", undefined],
    ["@bao", undefined],
  ]);
  s.answer.refuse = () => undefined;
  expect((await s.send())?.sent).toEqual(["@mai", "@bao"]);
});

it("sends to nobody when the name can't be read, or was not on screen yet", async () => {
  const away = setup("@mai", undefined, 2, () => {
    throw new ApiError("offline", "no answer", 0);
  });
  expect(await away.send()).toEqual({ sent: [], failed: ["@mai"] });
  expect(away.calls).toEqual([]);
  expect(away.list.getState().boxes[0]?.failed).toBeTruthy();
  const early = setup("@mai", undefined, 2, () => kept("long.dinh"));
  expect(await early.send()).toEqual({ sent: [], failed: ["@mai"], named: true });
  expect(early.calls).toEqual([]);
  expect(early.line.getState()).toMatchObject({ name: "long.dinh", look: expect.stringContaining("press again") });
});

it("locks the name while it goes from one to the next", async () => {
  const s = setup("@mai, @bao", undefined, 2, () => kept("long.dinh"));
  await s.line.load();
  const busy: boolean[] = [];
  s.answer.refuse = () => void busy.push(s.line.getState().busy);
  await s.send();
  expect(busy[0]).toBe(true);
  expect(s.line.getState().busy).toBe(false);
});

it("sends nothing when the line shows another source than the one it goes through", async () => {
  const s = setup("@mai", undefined, 2, () => kept("long.dinh"));
  await s.line.load();
  const { call, list, line } = s;
  expect(await sendCopies({ call } as never, list, { id: "t_1", hostId: "h1", line })).toEqual({ sent: [], failed: ["@mai"] });
  expect(s.calls).toEqual([]);
  expect(line.getState()).toMatchObject({ name: "long.dinh", busy: false });
});

it("makes the name live only on the source the copies went through", async () => {
  const s = setup("@mai", undefined, 2, () => ({ ...kept("long.dinh"), server: "two.test" }));
  const own = new NameLine({ call: s.call } as never);
  own.subscribe(() => undefined);
  await own.load();
  await s.line.load("h1");
  const { call, list, line } = s;
  await sendCopies({ call } as never, list, { id: "t_1", hostId: "h1", line });
  expect([line.getState().name, own.getState().name]).toEqual(["", "long.dinh"]);
});

/** A line for a server that has no @names. */
const nameless = () => new NameLine({ call: async () => ({}) } as never);

it("tells each person about a page with one call, keeps who failed, and says when no email went out", async () => {
  const list = new PeopleList(readRecipient);
  list.type("mai@example.com, @bao,");
  const call = vi.fn(async (_: string, { body }: { body: { to: string } }) => {
    if (body.to === "@bao") throw new ApiError("not_found", "Nobody has this handle", 404);
    return { to: body.to, state: "told", no_mail: true };
  });
  const done = await tellPeople({ call } as never, list, { page: "sc1", hostId: "", line: nameless() });
  expect(call.mock.calls).toEqual([
    ["publish-tell", { params: { id: "sc1" }, body: { to: "mai@example.com" } }],
    ["publish-tell", { params: { id: "sc1" }, body: { to: "@bao" } }],
  ]);
  expect(done).toEqual({ sent: ["mai@example.com"], failed: ["@bao"], noMail: true });
  expect(list.getState().boxes.map((b) => b.name)).toEqual(["@bao"]);
  expect(copiesSentLine({ sent: ["@bao"], failed: [], noMail: true })).toBe("Sent to @bao. No email sent: this server doesn't send email");
});

it("counts links separately from people, even before anyone accepts", () => {
  const link = { audience: "link", version: 1 };
  expect(copiesSentCount([link])).toBe("1 link");
  expect(copiesSentCount([link, link, { to: "@mai", version: 2 }])).toBe("To @mai · version 2 · 2 links");
});

it("says who has a copy, or how many people", () => {
  expect(copiesSentCount([{ to: "@thu", version: 3 }])).toBe("To @thu · version 3");
  expect(
    copiesSentCount([
      { to: "@thu", version: 3 },
      { to: "@mai", version: 1 },
      { to: "@thu", version: 4 },
    ]),
  ).toBe("To 2 people");
});

it("offers those you gave something to before once each, never somebody blocked or without a handle", () => {
  const p = (handle: string) => ({ id: `o_${handle}`, handle, name: handle, server: "c.test" });
  const all = { sent_to: [p("mai"), p("bao"), { ...p("x"), handle: "" }], contacts: [p("mai"), p("thu")], blocked: [p("bao")] };
  expect(latelyGivenTo(all).map((x) => x.handle)).toEqual(["mai", "thu"]);
  expect(latelyGivenTo({ contacts: [], blocked: [] })).toEqual([]);
});

it("says that no email went out when the server that holds the copies sends none", async () => {
  const { list } = setup("@lan, ");
  const done = await sendCopies({ call: async () => ({ id: "sc_1", no_mail: true }) } as never, list, {
    id: "t_1",
    hostId: "",
    line: nameless(),
  });
  expect(copiesSentLine(done!)).toBe("Sent to @lan. No email sent: this server doesn't send email");
});

it("makes the page only when somebody can be told, and tells those who were in the field at the press", async () => {
  const { list } = setup("mai@, ");
  const told: string[] = [];
  const client = { call: async (_: string, o: Send) => (told.push(`${o.params.id} ${o.body.to}`), {}) } as never;
  let made: (id: string) => void = () => undefined;
  const page = vi.fn(() => new Promise<string>((resolve) => (made = resolve)));
  expect(await tellPeople(client, list, { page, hostId: "", line: nameless() })).toBeUndefined();
  expect(page).not.toHaveBeenCalled();
  list.put("@mai");
  const done = tellPeople(client, list, { page, hostId: "", line: nameless() });
  list.type("@bao, ");
  list.remove(list.ready()[0]!.id);
  await vi.waitFor(() => expect(page).toHaveBeenCalled());
  made("sc9");
  expect((await done)?.sent).toEqual(["@mai"]);
  expect(told).toEqual(["sc9 @mai"]);
});

it("keeps everybody in the field when the page can't be made", async () => {
  const { list } = setup("@mai, ");
  const no = new ApiError("invalid", "no", 400);
  await expect(tellPeople({ call: vi.fn() } as never, list, { page: () => Promise.reject(no), hostId: "", line: nameless() })).rejects.toBe(
    no,
  );
  expect(list.getState()).toMatchObject({ busy: false, boxes: [{ name: "@mai" }] });
});

it("knows whether an email address is among those it goes to, also one still typed", () => {
  const { list } = setup("@mai, lan@, ");
  expect(hasEmails(list)).toBe(false);
  list.type("lan@x.com");
  expect(hasEmails(list)).toBe(true);
});

it("tells people under the name the line shows, and makes no page before that name was seen", async () => {
  const told = vi.fn(async (_: { to: string; as?: string }) => ({}));
  const client = {
    call: async (name: string, o: { body: { to: string; as?: string } }) => (name === "publish-tell" ? told(o.body) : kept("long.dinh")),
  } as never;
  const { list } = setup("@mai, ");
  const line = new NameLine(client);
  const page = vi.fn(async () => "sc1");
  // The name comes on screen with the first press: nobody is told and nothing is public yet.
  expect(await tellPeople(client, list, { page, hostId: "", line })).toEqual({ sent: [], failed: ["@mai"], named: true });
  expect([page.mock.calls.length, told.mock.calls.length]).toEqual([0, 0]);
  expect((await tellPeople(client, list, { page, hostId: "", line }))?.sent).toEqual(["@mai"]);
  expect(told.mock.calls).toEqual([[{ to: "@mai", as: "long.dinh" }]]);
  expect(line.getState().name).toBe("");
});

it("keeps everybody in the field when the name is refused while telling, and marks nobody for it", async () => {
  let refuse = true;
  const client = {
    call: async (name: string) => {
      if (name !== "publish-tell") return kept("long.dinh");
      if (refuse) throw refusal("handle_changed");
      return {};
    },
  } as never;
  const { list } = setup("@mai, @bao, ");
  const line = new NameLine(client);
  await line.load();
  const how = { page: "sc1", hostId: "", line };
  const done = await tellPeople(client, list, how);
  expect(done).toEqual({ sent: [], failed: ["@mai", "@bao"], named: true });
  // Said once, by the line above Send.
  expect(copiesNotSentLine(done!)).toBe("");
  expect(list.getState().boxes.map((b) => b.failed)).toEqual([undefined, undefined]);
  refuse = false;
  expect((await tellPeople(client, list, how))?.sent).toEqual(["@mai", "@bao"]);
});

describe("a lost answer is never called not sent", () => {
  const own = () => ({ handle: "", suggested: "first", people_field: "known" });
  const ids = (calls: Send[]) => new Set(calls.map((c) => c.body.send_id)).size;

  it("says that it may have arrived, open and closed, beside those who were really not reached", async () => {
    const s = setup("@mai, @bao", lost);
    const done = await s.send();
    expect(copiesNotSentLine(done!)).toBe("Not sent to @bao. It may have reached @mai. Press Send again: no one gets it twice.");
    expect(copiesNotSentLine(done!, true)).toBe(
      "Not sent to @bao. Open Share to try again. It may have reached @mai. Open Share and look at the copies first.",
    );
  });

  it("says so too when the source it goes through didn't answer", async () => {
    const s = setup("@mai", () => new ApiError("unavailable", "Team did not answer", 503));
    expect(copiesNotSentLine((await s.send("h1"))!)).not.toContain("Not sent");
    expect(s.list.getState().boxes[0]?.failed).toBe("Team did not answer. It may have arrived. Press Send again: no one gets it twice.");
  });

  it("still says so when the next press stops at your own name", async () => {
    const s = setup("@mai", lost, 2, own);
    await s.line.load();
    await s.send();
    s.line.change();
    s.line.type("!");
    const done = await s.send();
    expect(s.calls).toHaveLength(1);
    expect(copiesNotSentLine(done!, true)).not.toContain("Not sent");
    expect(s.list.getState().boxes[0]?.failed).toContain("may have arrived");
  });

  it.each([
    ["the name is refused", new ApiError("conflict", "x", 409, undefined, undefined, { reason: "handle_changed" })],
    ["the first try is still on its way", new ApiError("conflict", "a copy for @mai is being sent right now", 409)],
    ["the sign-in ended", new ApiError("unauthorized", "sign in", 401)],
    ["it is asked too often", new ApiError("rate_limited", "too many", 429)],
  ])("goes on under the same id when at the next press %s", async (_, error) => {
    const s = setup("@mai", lost, 2, own);
    await s.line.load();
    await s.send();
    s.answer.refuse = () => error;
    expect((await s.send())?.lost).toEqual(["@mai"]);
    s.answer.refuse = () => undefined;
    expect((await s.send())?.sent).toEqual(["@mai"]);
    expect([s.calls.length, ids(s.calls)]).toEqual([3, 1]);
  });

  it("keeps the id for a name taken out of the field and added again, but not for another source", async () => {
    const s = setup("@mai", lost);
    await s.send();
    s.list.remove(s.list.getState().boxes[0]!.id);
    s.list.type("@Mai");
    await s.send();
    expect([s.calls.length, ids(s.calls)]).toEqual([2, 1]);
    s.list.remove(s.list.getState().boxes[0]!.id);
    s.list.type("@mai");
    s.answer.refuse = () => undefined;
    await s.send("h2");
    expect(ids(s.calls)).toBe(2);
  });

  it("is over once the server says what became of it", async () => {
    const s = setup("@mai", lost);
    await s.send();
    s.answer.refuse = () => new ApiError("not_found", "the copy was sent and then removed", 404);
    expect(copiesNotSentLine((await s.send())!)).toBe("Not sent to @mai.");
    s.answer.refuse = () => undefined;
    await s.send();
    expect(ids(s.calls)).toBe(2);
  });
});

it("never says that somebody wasn't told about a page when the answer was lost, and asks again without a look first", async () => {
  const { list } = setup("@mai, ");
  let refuse: ApiError | undefined = lost();
  const call = vi.fn(async (_: string) => {
    if (refuse) throw refuse;
    return {};
  });
  const how = { page: "sc1", hostId: "", line: nameless() };
  const done = await tellPeople({ call } as never, list, how);
  expect(copiesNotSentLine(done!)).toBe("It may have reached @mai. Press Send again: no one gets it twice.");
  expect(copiesNotSentLine(done!, true)).toBe("It may have reached @mai. Open Share to send it again: no one gets it twice.");
  refuse = undefined;
  expect(await tellPeople({ call } as never, list, how)).toEqual({ sent: ["@mai"], failed: [] });
  // Only an older server could make two of it, and that one can't tell anybody: there is nothing to ask it.
  expect(call.mock.calls.map(([name]) => name)).toEqual(["publish-tell", "publish-tell"]);
});
